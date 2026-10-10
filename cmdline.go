package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gdamore/tcell/v2"
	"gitlab.com/koushamad/tuikit/cmdline"
	"gitlab.com/koushamad/tuikit/ui"

	"gitlab.com/koushamad/watui/config"
)

// The command line (: as in vim), the same one as caltui's, contui's,
// mailtui's and amtui's: a menu of what fits the word being typed (tab or
// ↑↓ choose, enter takes), a hint of what the command takes, the history
// on ↑ when the line is empty. It is drawn over the bottom rows after the
// screen is drawn.

var cmdLine *cmdline.Line

type cmdProvider struct{}

var watuiCommands = [][2]string{
	{"chat NAME", "open a chat (the menu lists them)"},
	{"find TEXT", "find in this chat (n / N move)"},
	{"search TEXT", "search every loaded chat"},
	{"unread", "only the chats with unread messages, or all again"},
	{"sort recent|unread|name", "the order of the chats"},
	{"read", "mark this chat read"},
	{"backlog", "load older messages of this chat"},
	{"sync", "ask your phone for older messages of every chat"},
	{"upload PATH", "send a file (the menu lists files)"},
	{"sendimage PATH", "send a picture"},
	{"sendvideo PATH", "send a video"},
	{"sendaudio PATH", "send a sound file"},
	{"info", "about this chat"},
	{"subject TEXT", "the group's subject"},
	{"leave", "leave this group"},
	{"create USER... SUBJECT", "a new group"},
	{"add USER", "add someone to this group"},
	{"remove USER", "remove someone from this group"},
	{"admin USER", "make someone an admin"},
	{"removeadmin USER", "take admin away"},
	{"connect", "connect again"},
	{"disconnect", "close the connection"},
	{"logout", "forget the login (link again with the phone)"},
	{"reset", "forget the session and link again"},
	{"log", "the log (esc closes)"},
	{"commands", "every command, in the log"},
	{"help", "every key (also ?)"},
	{"q", "quit"},
}

var fileCommands = map[string]bool{"upload": true, "sendimage": true, "sendvideo": true, "sendaudio": true}

func (cmdProvider) Suggest(l *cmdline.Line) ([]cmdline.Suggestion, int) {
	word, from, _, fields := l.Word()
	if len(fields) == 0 || len(fields) == 1 && word != "" {
		var opts []cmdline.Suggestion
		for _, c := range watuiCommands {
			n := strings.Fields(c[0])[0]
			opts = append(opts, cmdline.Suggestion{Insert: n, Label: n, Detail: c[1]})
		}
		return cmdline.Match(opts, word), from
	}
	name := strings.ToLower(fields[0])
	before := l.Before()
	start := len([]rune(fields[0])) + 1
	rest := strings.TrimSpace(string([]rune(before)[min(start, len([]rune(before))):]))
	switch {
	case name == "chat" || name == "open":
		if _, taken := l.Picked[strings.Trim(rest, `"`)]; taken && strings.HasSuffix(before, " ") {
			return nil, from // chosen already: enter opens it
		}
		return chatSuggestions(rest), start
	case name == "sort":
		var opts []cmdline.Suggestion
		for _, s := range []string{"recent", "unread", "name"} {
			opts = append(opts, cmdline.Suggestion{Insert: s, Label: s})
		}
		return cmdline.Match(opts, word), from
	case fileCommands[name]:
		return fileSuggestions(strings.Trim(rest, `"`)), start
	case name == "help":
		return nil, from
	}
	return nil, from
}

func (cmdProvider) Hint(text string) string {
	f := strings.Fields(text)
	if len(f) == 0 {
		return "a command: chat, find, search, upload, sort, read, help ...  (tab or ↑↓ choose, enter takes)"
	}
	for _, c := range watuiCommands {
		if strings.Fields(c[0])[0] == strings.ToLower(f[0]) {
			return c[0] + ": " + c[1]
		}
	}
	return ""
}

func chatSuggestions(q string) []cmdline.Suggestion {
	lq := strings.ToLower(strings.Trim(q, `"`))
	var first, then []cmdline.Suggestion
	for _, c := range list.all {
		name := chatName(c)
		ln := strings.ToLower(name)
		ins := name
		if strings.ContainsAny(ins, ` "'`) {
			ins = `"` + strings.ReplaceAll(ins, `"`, `\"`) + `"`
		}
		detail := ""
		if c.Unread > 0 {
			detail = fmt.Sprintf("%d unread", c.Unread)
		}
		sg := cmdline.Suggestion{Insert: ins, Label: name, Detail: detail, ID: c.Id}
		switch {
		case lq == "" || strings.HasPrefix(ln, lq):
			first = append(first, sg)
		case strings.Contains(ln, lq):
			then = append(then, sg)
		}
	}
	out := append(first, then...)
	if len(out) > 200 {
		out = out[:200]
	}
	return out
}

// fileSuggestions lists the files of the folder being typed.
func fileSuggestions(typed string) []cmdline.Suggestion {
	path := typed
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, path[2:])
	}
	dir, base := filepath.Split(path)
	shownDir, _ := filepath.Split(typed)
	if dir == "" {
		dir, shownDir = ".", ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []cmdline.Suggestion
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, ".") && !strings.HasPrefix(base, ".") {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(n), strings.ToLower(base)) {
			continue
		}
		ins := shownDir + n
		label := n
		if e.IsDir() {
			ins += "/"
			label += "/"
		}
		if strings.ContainsAny(ins, ` "'`) {
			ins = `"` + ins + `"`
		}
		out = append(out, cmdline.Suggestion{Insert: ins, Label: label})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

func openCmdline() {
	if cmdLine == nil {
		cmdLine = cmdline.New(filepath.Join(filepath.Dir(config.GetConfigFilePath()), "history"))
	}
	cmdLine.Open("", cmdProvider{})
}

// cmdlineKey handles a key while the line is open.
func cmdlineKey(ev *tcell.EventKey) {
	res, line := cmdLine.Key(teaKey(ev), cmdProvider{})
	switch res {
	case cmdline.Run:
		setMode(modeNormal)
		runLine(line)
	case cmdline.Closed:
		setMode(modeNormal)
	}
}

// runLine runs a command line; :chat with the chat chosen in the menu.
func runLine(line string) {
	args, err := cmdline.SplitArgs(line)
	if err != nil {
		flash(err.Error())
		return
	}
	if len(args) == 0 {
		return
	}
	if name := strings.ToLower(args[0]); name == "chat" || name == "open" {
		q := strings.Join(args[1:], " ")
		id, ok := cmdLine.Picked[q]
		for _, c := range list.all {
			if (ok && c.Id == id) || (!ok && strings.EqualFold(chatName(c), q)) {
				list.SetFilter("")
				list.SelectId(c.Id)
				openChat(c)
				return
			}
		}
		if s := chatSuggestions(q); len(s) == 1 {
			for _, c := range list.all {
				if c.Id == s[0].ID {
					list.SetFilter("")
					list.SelectId(c.Id)
					openChat(c)
					return
				}
			}
		}
		flash("no chat " + q)
		return
	}
	if fileCommands[strings.ToLower(args[0])] && len(args) > 1 {
		p := args[1]
		if strings.HasPrefix(p, "~/") {
			home, _ := os.UserHomeDir()
			p = filepath.Join(home, p[2:])
		}
		args[1] = p
	}
	runCommand(strings.Join(args, " "))
}

// teaKey turns a tcell key into the Bubble Tea key the line understands.
func teaKey(ev *tcell.EventKey) tea.KeyMsg {
	switch ev.Key() {
	case tcell.KeyRune:
		if ev.Rune() == ' ' {
			return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		}
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ev.Rune()}}
	case tcell.KeyEnter:
		return tea.KeyMsg{Type: tea.KeyEnter}
	case tcell.KeyEscape:
		return tea.KeyMsg{Type: tea.KeyEsc}
	case tcell.KeyTab:
		return tea.KeyMsg{Type: tea.KeyTab}
	case tcell.KeyBacktab:
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case tcell.KeyDelete:
		return tea.KeyMsg{Type: tea.KeyDelete}
	case tcell.KeyUp:
		return tea.KeyMsg{Type: tea.KeyUp}
	case tcell.KeyDown:
		return tea.KeyMsg{Type: tea.KeyDown}
	case tcell.KeyLeft:
		return tea.KeyMsg{Type: tea.KeyLeft}
	case tcell.KeyRight:
		return tea.KeyMsg{Type: tea.KeyRight}
	case tcell.KeyHome:
		return tea.KeyMsg{Type: tea.KeyHome}
	case tcell.KeyEnd:
		return tea.KeyMsg{Type: tea.KeyEnd}
	case tcell.KeyCtrlA:
		return tea.KeyMsg{Type: tea.KeyCtrlA}
	case tcell.KeyCtrlE:
		return tea.KeyMsg{Type: tea.KeyCtrlE}
	case tcell.KeyCtrlU:
		return tea.KeyMsg{Type: tea.KeyCtrlU}
	case tcell.KeyCtrlW:
		return tea.KeyMsg{Type: tea.KeyCtrlW}
	case tcell.KeyCtrlK:
		return tea.KeyMsg{Type: tea.KeyCtrlK}
	case tcell.KeyCtrlN:
		return tea.KeyMsg{Type: tea.KeyCtrlN}
	case tcell.KeyCtrlP:
		return tea.KeyMsg{Type: tea.KeyCtrlP}
	case tcell.KeyCtrlB:
		return tea.KeyMsg{Type: tea.KeyCtrlB}
	case tcell.KeyCtrlF:
		return tea.KeyMsg{Type: tea.KeyCtrlF}
	case tcell.KeyCtrlD:
		return tea.KeyMsg{Type: tea.KeyCtrlD}
	}
	return tea.KeyMsg{}
}

// paintCmdline draws the open line over the bottom rows of the screen
// (only the rows it uses).
func paintCmdline(s tcell.Screen) {
	if curMode != modeCommand || cmdLine == nil {
		return
	}
	w, h := s.Size()
	ch := min(12, h)
	cv := ui.NewCanvas(w, ch)
	cmdLine.Draw(cv, hexOf(th.sel), hexOf(th.accent))
	for y := 0; y < ch; y++ {
		used := false
		for x := 0; x < w; x++ {
			if c := cv.At(x, y); c.R != ' ' || c.St != (ui.Style{}) {
				used = true
				break
			}
		}
		if !used {
			continue
		}
		sy := h - ch + y
		for x := 0; x < w; x++ {
			c := cv.At(x, y)
			s.SetContent(x, sy, c.R, nil, tcellStyle(c.St))
		}
	}
	// the cursor cell is drawn by the line itself; hide the terminal's
	s.HideCursor()
}

func hexOf(c tcell.Color) string {
	if c == tcell.ColorDefault {
		return ""
	}
	return fmt.Sprintf("#%06x", c.Hex())
}

func tcellStyle(st ui.Style) tcell.Style {
	t := th.style()
	if st.FG != "" {
		t = t.Foreground(tcell.GetColor(st.FG))
	}
	if st.BG != "" {
		t = t.Background(tcell.GetColor(st.BG))
	}
	return t.Bold(st.Bold).Dim(st.Faint).Underline(st.Under).Italic(st.Italic)
}
