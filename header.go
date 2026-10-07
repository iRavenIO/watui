package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-sixel"
	"github.com/normen/whatscli/config"
	"github.com/normen/whatscli/messages"
	"github.com/rivo/tview"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// The chat header: the open chat's profile picture next to its name. In
// terminals that speak Sixel (foot) the picture is drawn at full resolution,
// as a circle; elsewhere tview draws it with coloured blocks.

const headerRows = 4

var (
	header       *tview.Flex
	headerAvatar *tview.Box   // where the Sixel picture goes
	headerImage  *tview.Image // block fallback
	headerText   *tview.TextView

	sixelOK bool

	avatarMu    sync.Mutex
	avatarFor   string      // chat whose picture is loaded
	avatarImg   image.Image // nil: none (yet)
	sixelCache  = map[string]string{}
	lastPainted string
)

func makeHeader() *tview.Flex {
	headerText = tview.NewTextView().SetDynamicColors(true)
	headerText.SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	headerAvatar = tview.NewBox()
	headerAvatar.SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	headerImage = tview.NewImage()
	headerImage.SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	header = tview.NewFlex()
	header.SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	if sixelOK {
		header.AddItem(headerAvatar, avatarCols(), 0, false)
	} else {
		header.AddItem(headerImage, headerRows*2, 0, false)
	}
	header.AddItem(tview.NewBox().SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background]), 1, 0, false)
	header.AddItem(headerText, 0, 1, false)
	setHeader(messages.Chat{})
	app.SetAfterDrawFunc(paintAvatar)
	return header
}

// avatarCols is how many columns a square picture headerRows tall needs.
func avatarCols() int {
	cw, ch := cellPixels()
	if cw == 0 {
		return headerRows * 2
	}
	return (headerRows*ch + cw - 1) / cw
}

// setHeader shows the chat's name and kind and starts loading its picture.
func setHeader(chat messages.Chat) {
	if chat.Id == "" {
		headerText.SetText("\n[::d]no chat selected[::-]")
		showAvatar("", nil)
		return
	}
	name := chat.Name
	if name == "" {
		name = strings.TrimSuffix(strings.TrimSuffix(chat.Id, messages.GROUPSUFFIX), messages.CONTACTSUFFIX)
	}
	kind := "\U000F0004 contact · +" + strings.TrimSuffix(chat.Id, messages.CONTACTSUFFIX)
	if chat.IsGroup {
		kind = "\U000F0849 group"
	}
	if strings.HasSuffix(chat.Id, "@lid") {
		kind = "\U000F0004 contact"
	}
	unread := ""
	if chat.Unread > 0 {
		unread = fmt.Sprintf("\n[%s]%d unread[-]", config.Config.Colors.UnreadCount, chat.Unread)
	}
	headerText.SetText(fmt.Sprintf("\n[::b]%s[::-]\n[::d]%s[::-]%s", tview.Escape(rtlLines(name)), tview.Escape(kind), unread))
	if avatarLoaded(chat.Id) {
		return
	}
	showAvatar(chat.Id, nil)
	id := chat.Id
	go func() {
		path, err := sessionManager.Avatar(id)
		if err != nil {
			return
		}
		img := loadImage(path)
		app.QueueUpdateDraw(func() {
			if currentReceiver.Id == id {
				showAvatar(id, img)
			}
		})
	}()
}

func avatarLoaded(id string) bool {
	avatarMu.Lock()
	defer avatarMu.Unlock()
	return avatarFor == id && avatarImg != nil
}

func showAvatar(id string, img image.Image) {
	avatarMu.Lock()
	avatarFor, avatarImg = id, img
	avatarMu.Unlock()
	if !sixelOK {
		if img == nil {
			headerImage.SetImage(nil)
		} else {
			headerImage.SetImage(circle(img, 64, nil))
		}
	}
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

// paintAvatar draws the Sixel picture into the header after every frame.
// The cells under it are locked, so tcell never paints over the picture.
func paintAvatar(screen tcell.Screen) {
	if !sixelOK || headerAvatar == nil {
		return
	}
	x, y, w, h := headerAvatar.GetRect()
	if w <= 0 || h <= 0 {
		return
	}
	avatarMu.Lock()
	id, img := avatarFor, avatarImg
	avatarMu.Unlock()
	tty, ok := screen.Tty()
	if !ok {
		return
	}
	// Cells under a picture stay blank, so tcell never repaints them: wipe
	// the old picture ourselves before showing another one or none.
	clear := func() {
		for r := 0; r < h; r++ {
			fmt.Fprintf(tty, "\x1b7\x1b[%d;%dH\x1b[0m%s\x1b8", y+r+1, x+1, strings.Repeat(" ", w))
		}
	}
	if img == nil {
		if lastPainted != "" {
			clear()
			lastPainted = ""
		}
		screen.LockRegion(x, y, w, h, false)
		return
	}
	cw, ch := cellPixels()
	if cw == 0 {
		return
	}
	side := h * ch
	side -= side % 6 // whole Sixel bands, so the picture never spills a row
	key := fmt.Sprintf("%s@%d", id, side)
	data, ok := sixelCache[key]
	if !ok {
		var buf bytes.Buffer
		enc := sixel.NewEncoder(&buf)
		enc.Transparent = true
		if enc.Encode(circle(img, side, nil)) != nil {
			return
		}
		data = buf.String()
		sixelCache[key] = data
	}
	if key != lastPainted && lastPainted != "" {
		clear() // the new picture has transparent corners
	}
	screen.LockRegion(x, y, w, h, true)
	fmt.Fprintf(tty, "\x1b7\x1b[%d;%dH%s\x1b8", y+1, x+1, data)
	lastPainted = key
}

// cellPixels is the terminal cell size in pixels, 0 when unknown.
func cellPixels() (int, int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Xpixel == 0 || ws.Col == 0 || ws.Row == 0 {
		return 0, 0
	}
	return int(ws.Xpixel) / int(ws.Col), int(ws.Ypixel) / int(ws.Row)
}

// probeSixel asks the terminal (DA1) whether it supports Sixel graphics.
// Run it before tview takes over the terminal. WHATSCLI_SIXEL=0/1 overrides.
func probeSixel() bool {
	switch os.Getenv("WHATSCLI_SIXEL") {
	case "0":
		return false
	case "1":
		return true
	}
	in, out := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(in) || !term.IsTerminal(out) {
		return false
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
