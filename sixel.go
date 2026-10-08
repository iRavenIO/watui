package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-sixel"
	"gitlab.com/koushamad/watui/messages"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// Profile pictures. In terminals that speak Sixel (foot) they are real
// pictures, cut into circles; elsewhere, and while one loads, a grey icon.
//
// Views call avatarSpot() while drawing to say where a picture goes; after
// the frame is drawn, paintAvatars() puts the pictures there and locks those
// cells so tcell never paints over them.

var sixelOK bool

type spot struct {
	x, y, w, h int
	id         string
}

var (
	spots      []spot                // requested during this frame
	painted    = map[[2]int]string{} // top-left cell -> what is drawn there
	sixelCache = map[string]string{}

	avatarMu      sync.Mutex
	avatarImgs    = map[string]image.Image{} // nil value: has none
	avatarPending = map[string]bool{}
	avatarSlots   = make(chan struct{}, 3) // concurrent downloads
)

// avatarSize is the cells a round picture h rows tall takes, as w x h.
func avatarCols(h int) int {
	cw, ch := cellPixels()
	if !sixelOK || cw == 0 {
		return h * 2
	}
	return (h*ch + cw - 1) / cw
}

// avatar returns the chat's picture, starting a download the first time.
func avatar(id string) image.Image {
	avatarMu.Lock()
	img, known := avatarImgs[id]
	if known || avatarPending[id] || id == "" || sessionManager == nil {
		avatarMu.Unlock()
		return img
	}
	avatarPending[id] = true
	avatarMu.Unlock()
	go func() {
		avatarSlots <- struct{}{}
		defer func() { <-avatarSlots }()
		var img image.Image
		path, err := sessionManager.Avatar(id)
		if err == nil {
			img = loadImage(path)
		}
		avatarMu.Lock()
		delete(avatarPending, id)
		if err == nil || errors.Is(err, messages.ErrNoAvatar) {
			avatarImgs[id] = img // remember "none" too
		}
		avatarMu.Unlock()
		if img != nil {
			app.QueueUpdateDraw(func() {})
		}
	}()
	return nil
}

// avatarSpot asks for the chat's picture at x, y. It reports whether a
// picture will be painted there, so the caller can leave the cells blank.
func avatarSpot(x, y, w, h int, id string) bool {
	if !sixelOK || avatar(id) == nil {
		return false
	}
	spots = append(spots, spot{x, y, w, h, id})
	return true
}

var lastW, lastH int

func beforeDraw(screen tcell.Screen) bool {
	spots = spots[:0]
	// A resize repaints the whole screen and wipes every picture.
	if w, h := screen.Size(); w != lastW || h != lastH {
		lastW, lastH = w, h
		if cw, ch := cellPixels(); cw > 0 {
			for pos, key := range painted {
				pw, ph := spotCells(key, cw, ch)
				screen.LockRegion(pos[0], pos[1], pw, ph, false)
			}
		}
		painted = map[[2]int]string{}
	}
	return false
}

// paintAvatars draws this frame's pictures and wipes the ones that left.
func paintAvatars(screen tcell.Screen) {
	if !sixelOK {
		return
	}
	tty, ok := screen.Tty()
	if !ok {
		return
	}
	cw, ch := cellPixels()
	if cw == 0 {
		return
	}
	clear := func(x, y, w, h int) {
		for r := 0; r < h; r++ {
			fmt.Fprintf(tty, "\x1b7\x1b[%d;%dH\x1b[0m%s\x1b8", y+r+1, x+1, strings.Repeat(" ", w))
		}
	}
	now := map[[2]int]string{}
	for _, sp := range spots {
		side := sp.h * ch
		side -= side % 6 // whole Sixel bands, so the picture never spills a row
		key := fmt.Sprintf("%s@%d", sp.id, side)
		pos := [2]int{sp.x, sp.y}
		now[pos] = key
		if painted[pos] == key {
			screen.LockRegion(sp.x, sp.y, sp.w, sp.h, true)
			continue // still on screen: tcell has not touched locked cells
		}
		data, ok := sixelCache[key]
		if !ok {
			avatarMu.Lock()
			img := avatarImgs[sp.id]
			avatarMu.Unlock()
			if img == nil {
				continue
			}
			var buf bytes.Buffer
			enc := sixel.NewEncoder(&buf)
			enc.Transparent = true
			if enc.Encode(circle(img, side, nil)) != nil {
				continue
			}
			data = buf.String()
			sixelCache[key] = data
		}
		// The picture has transparent corners, so whatever the cells showed
		// before (a placeholder, another picture) would shine through; and
		// locked cells are never repainted by tcell. Wipe them first.
		clear(sp.x, sp.y, sp.w, sp.h)
		screen.LockRegion(sp.x, sp.y, sp.w, sp.h, true)
		fmt.Fprintf(tty, "\x1b7\x1b[%d;%dH%s\x1b8", sp.y+1, sp.x+1, data)
	}
	for pos, key := range painted {
		if _, still := now[pos]; !still && key != "" {
			// Gone (scrolled, chat closed): unlock and wipe. The size comes
			// from the key's pixel side.
			w, h := spotCells(key, cw, ch)
			screen.LockRegion(pos[0], pos[1], w, h, false)
			clear(pos[0], pos[1], w, h)
		}
	}
	painted = now
}

// spotCells is the cells a painted picture covers, from its cache key.
func spotCells(key string, cw, ch int) (int, int) {
	var side int
	fmt.Sscanf(key[strings.LastIndex(key, "@")+1:], "%d", &side)
	return (side + cw - 1) / cw, (side + ch - 1) / ch
}

func loadImage(path string) image.Image {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return img
}

// circle scales img to size x size and makes everything outside the circle
// transparent (or bg, when given).
func circle(img image.Image, size int, bg color.Color) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	r := float64(size) / 2
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := float64(x)+0.5-r, float64(y)+0.5-r
			if dx*dx+dy*dy > r*r {
				if bg != nil {
					dst.Set(x, y, bg)
				} else {
					dst.SetNRGBA(x, y, color.NRGBA{})
				}
			}
		}
	}
	return dst
}

// cellPixels is the terminal cell size in pixels, 0 when unknown.
func cellPixels() (int, int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Xpixel == 0 || ws.Col == 0 || ws.Row == 0 {
		if sixelTerminal(runtime.GOOS, os.Getenv) {
			return 9, 18 // the terminal does not report pixels, assume a common cell
		}
		return 0, 0
	}
	return int(ws.Xpixel) / int(ws.Col), int(ws.Ypixel) / int(ws.Row)
}

// probeSixel asks the terminal (DA1) whether it supports Sixel graphics.
// Run it before tview takes over the terminal. WATUI_SIXEL=0/1 overrides (WHATSCLI_SIXEL still works).
func probeSixel() bool {
	switch sixelEnv() {
	case "0":
		return false
	case "1":
		return true
	}
	in, out := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(in) || !term.IsTerminal(out) {
		return false
	}
	if sixelTerminal(runtime.GOOS, os.Getenv) {
		return true
	}
	if w, _ := cellPixels(); w == 0 {
		return false // no pixel size, no way to size the picture
	}
	old, err := term.MakeRaw(in)
	if err != nil {
		return false
	}
	defer term.Restore(in, old)
	if _, err := os.Stdout.WriteString("\x1b[c"); err != nil {
		return false
	}
	var reply []byte
	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		fds := []unix.PollFd{{Fd: int32(in), Events: unix.POLLIN}}
		if n, err := unix.Poll(fds, int(time.Until(deadline).Milliseconds())+1); n <= 0 || err != nil {
			break
		}
		buf := make([]byte, 128)
		n, err := unix.Read(in, buf)
		if n <= 0 || err != nil {
			break
		}
		reply = append(reply, buf[:n]...)
		if ok, done := parseDA1(reply); done {
			return ok
		}
	}
	return false
}

// parseDA1 reads ESC [ ? 62 ; 4 ; ... c, where attribute 4 means Sixel.
func parseDA1(b []byte) (sixel, done bool) {
	i := bytes.Index(b, []byte("\x1b[?"))
	if i < 0 {
		return false, false
	}
	rest := b[i+3:]
	j := bytes.IndexByte(rest, 'c')
	if j < 0 {
		return false, false
	}
	for _, p := range strings.Split(string(rest[:j]), ";") {
		if p == "4" {
			return true, true
		}
	}
	return false, true
}

// sixelEnv reads WATUI_SIXEL, or the name from before the rename.
func sixelEnv() string {
	if v := os.Getenv("WATUI_SIXEL"); v != "" {
		return v
	}
	return os.Getenv("WHATSCLI_SIXEL")
}
