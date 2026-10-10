package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gitlab.com/koushamad/watui/config"
	"gitlab.com/koushamad/watui/messages"
)

// VERSION is set at build time: -ldflags "-X main.VERSION=v1.2.0".
var VERSION string = "dev"

// The interface follows WhatsApp Web, driven like Vim:
//
//   NORMAL   move with j/k, open chats, act on messages
//   INSERT   type a message (i or a), Esc returns to NORMAL
//   COMMAND  :command, like Vim's command line
//   SEARCH   /text, filters the chat list or finds messages

type mode int

const (
	modeNormal mode = iota
	modeInsert
	modeCommand
	modeSearch
)

var (
	app            *tview.Application
	sessionManager *messages.SessionManager

	pages     *tview.Pages // main screen and the help overlay
	right     *tview.Pages // the conversation or the log
	list      *ChatList
	conv      *Conversation
	head      *ChatHeader
	convCol   *tview.Flex
	input     *tview.InputField
	replyBar  *tview.TextView
	preview   *tview.TextView // Persian being typed, shaped
	logView   *tview.TextView
	status    *tview.TextView
	statusRow *tview.Pages
	prompt    *tview.InputField

	current     messages.Chat // the open chat
	curMode     = modeNormal
	focusConv   bool // NORMAL mode: conversation (true) or chat list
	pendingG    bool // first g of gg / gx
	pendingX    bool // first x of xx (delete for everyone)
	replyTo     *messages.Message
	connected   bool
	flashText   string
	flashUntil  time.Time
	helpVisible bool
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v" || os.Args[1] == "version") {
		fmt.Println("watui", VERSION)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		if err := serve(); err != nil {
			fmt.Fprintln(os.Stderr, "watui:", err)
			os.Exit(1)
		}
		return
	}
	if remoteCommand(os.Args[1:]) {
		return
	}
	config.MigrateOldName()
	config.InitConfig()
	session, err := sessionForWindow() // a background watui steps aside
	if err != nil {
		fmt.Fprintln(os.Stderr, "watui:", err)
		os.Exit(1)
	}
	defer session.Close()
	sixelOK = probeSixel()
	sessionManager = &messages.SessionManager{}
	sessionManager.Init(UiHandler{})
	sessionManager.Incoming = func(m messages.Message) { tellIncoming(sessionManager, m) }

	app = tview.NewApplication()
	tview.Borders.HorizontalFocus, tview.Borders.VerticalFocus = tview.Borders.Horizontal, tview.Borders.Vertical
	tview.Borders.TopLeft, tview.Borders.TopRight = '╭', '╮'
	tview.Borders.BottomLeft, tview.Borders.BottomRight = '╰', '╯'
	tview.Borders.TopLeftFocus, tview.Borders.TopRightFocus = '╭', '╮'
	tview.Borders.BottomLeftFocus, tview.Borders.BottomRightFocus = '╰', '╯'

	list = NewChatList()
	list.SetBorder(true).SetTitle(" Chats ").SetTitleAlign(tview.AlignLeft)
	list.SetBorderColor(th.muted).SetTitleColor(th.fg)

	conv = NewConversation()
	head = NewChatHeader()

	replyBar = tview.NewTextView().SetDynamicColors(true)
	replyBar.SetBackgroundColor(th.sel)
	preview = tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignRight)
	preview.SetBackgroundColor(th.bg)

	input = tview.NewInputField().SetLabel(" ✎ ")
	input.SetBackgroundColor(th.bg)
	input.SetLabelColor(th.green)
	input.SetFieldBackgroundColor(th.bg)
	input.SetFieldTextColor(th.fg)
	input.SetPlaceholderTextColor(th.dim)
	input.SetChangedFunc(func(text string) { updatePreview(text) })
	input.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			send()
		}
	})

	convCol = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(head, 4, 0, false).
		AddItem(conv, 0, 1, false).
		AddItem(replyBar, 0, 0, false).
		AddItem(preview, 0, 0, false).
		AddItem(input, 1, 0, false)
	convCol.SetBorder(true).SetBorderColor(th.muted)
	convCol.SetBackgroundColor(th.bg)

	logView = tview.NewTextView().SetDynamicColors(true).SetScrollable(true)
	logView.SetChangedFunc(func() { app.Draw() })
	logView.SetBorder(true).SetTitle(" Log · Esc closes ").SetTitleAlign(tview.AlignLeft)
	logView.SetBorderColor(th.muted).SetBackgroundColor(th.bg)

	right = tview.NewPages().AddPage("conv", convCol, true, true).AddPage("log", logView, true, false)

	status = tview.NewTextView().SetDynamicColors(true)
	status.SetBackgroundColor(th.sel)
	prompt = tview.NewInputField()
	prompt.SetBackgroundColor(th.sel)
	prompt.SetFieldBackgroundColor(th.sel)
	prompt.SetFieldTextColor(th.fg)
	prompt.SetLabelColor(th.yellow)
	prompt.SetChangedFunc(func(text string) {
		if curMode == modeSearch && !focusConv {
			list.SetFilter(text) // the chat list filters as you type
		}
	})
	prompt.SetDoneFunc(promptDone)
	statusRow = tview.NewPages().AddPage("status", status, true, true).AddPage("prompt", prompt, true, false)

	body := tview.NewFlex().AddItem(list, 38, 0, false).AddItem(right, 0, 1, false)
	mainView := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(body, 0, 1, false).AddItem(statusRow, 1, 0, false)
	pages = tview.NewPages().AddPage("main", mainView, true, true)

	app.SetRoot(pages, true)
	app.EnableMouse(false)
	app.EnablePaste(true)
	app.SetInputCapture(onKey)
	app.SetBeforeDrawFunc(func(s tcell.Screen) bool {
		s.Fill(' ', th.style())
		return beforeDraw(s)
	})
	app.SetAfterDrawFunc(func(s tcell.Screen) {
		paintAvatars(s)
		paintCmdline(s)
	})
	setMode(modeNormal)
	go flashTicker()

	list.SetChats(sessionManager.Chats()) // saved from the last run
	if err := sessionManager.StartManager(); err != nil {
		printError(err)
	}
	startControl(sessionManager)
	app.Run()
}

// ---------- modes and focus ----------

func setMode(m mode) {
	curMode = m
	pendingG, pendingX = false, false
	switch m {
	case modeInsert:
		input.SetPlaceholder("")
		app.SetFocus(input)
		statusRow.SwitchToPage("status")
	case modeCommand:
		openCmdline()
		statusRow.SwitchToPage("status")
	case modeSearch:
		prompt.SetLabel("/").SetText("")
		statusRow.SwitchToPage("prompt")
		app.SetFocus(prompt)
	default:
		input.SetPlaceholder("press i to write a message")
		statusRow.SwitchToPage("status")
		if focusConv && current.Id != "" {
			app.SetFocus(conv)
		} else {
			focusConv = false
			app.SetFocus(list)
		}
	}
	refreshStatus()
}

func setFocusConv(on bool) {
	focusConv = on && current.Id != ""
	if focusConv {
		app.SetFocus(conv)
		list.SetBorderColor(th.muted)
		convCol.SetBorderColor(th.accent)
	} else {
		app.SetFocus(list)
		list.SetBorderColor(th.accent)
		convCol.SetBorderColor(th.muted)
	}
}

func onKey(ev *tcell.EventKey) *tcell.EventKey {
	switch ev.Key() {
	case tcell.KeyCtrlQ:
		quit()
		return nil
	case tcell.KeyCtrlC:
		return nil // never quit by accident; :q quits
	}
	if helpVisible {
		pages.HidePage("help")
		helpVisible = false
		return nil
	}
	switch curMode {
	case modeInsert:
		if ev.Key() == tcell.KeyEscape {
			setMode(modeNormal)
			return nil
		}
		return ev
	case modeCommand:
		cmdlineKey(ev)
		return nil
	case modeSearch:
		return ev // the prompt handles Enter and Esc
	}
	return normalKey(ev)
}

func normalKey(ev *tcell.EventKey) *tcell.EventKey {
	if name, _ := right.GetFrontPage(); name == "log" {
		switch {
		case ev.Key() == tcell.KeyEscape, ev.Rune() == 'q':
			right.SwitchToPage("conv")
			return nil
		case ev.Rune() == ':':
			setMode(modeCommand)
			return nil
		}
		return ev // let the log scroll
	}

	r := ev.Rune()
	if ev.Key() != tcell.KeyRune {
		r = 0
	}
	// Two-key commands.
	if pendingG {
		pendingG = false
		switch r {
		case 'g':
			if focusConv {
				conv.First()
			} else {
				list.First()
			}
		case 'x':
			messageCommand("url")
		}
		return nil
	}
	if r != 'x' {
		pendingX = false
	}

	switch ev.Key() {
	case tcell.KeyDown:
		r = 'j'
	case tcell.KeyUp:
		r = 'k'
	case tcell.KeyTab, tcell.KeyBacktab:
		setFocusConv(!focusConv)
		return nil
	case tcell.KeyEnter:
		if !focusConv {
			openChat(list.Current())
		}
		return nil
	case tcell.KeyEscape:
		if focusConv {
			conv.ClearSelection()
		} else if list.filter != "" {
			list.SetFilter("")
		}
		replyTo = nil
		updateReplyBar()
		return nil
	case tcell.KeyCtrlD, tcell.KeyCtrlU:
		d := 1
		if ev.Key() == tcell.KeyCtrlU {
			d = -1
		}
		if focusConv {
			_, _, _, h := conv.GetInnerRect()
			conv.Move(d * max(1, h/6))
		} else {
			list.Move(d * max(1, list.pageSize()/2))
		}
		return nil
	case tcell.KeyF1:
		showHelp()
		return nil
	}

	switch r {
	case 'j', 'k':
		d := 1
		if r == 'k' {
			d = -1
		}
		if focusConv {
			conv.Move(d)
		} else {
			list.Move(d)
		}
	case 'g':
		pendingG = true
	case 'G':
		if focusConv {
			conv.Last()
		} else {
			list.Last()
		}
	case 'h':
		setFocusConv(false)
	case 'l':
		if focusConv {
			break
		}
		if list.Current().Id != current.Id || current.Id == "" {
			openChat(list.Current())
		} else {
			setFocusConv(true)
		}
	case 'i', 'a':
		if current.Id != "" {
			setMode(modeInsert)
		}
	case 'r':
		if m := conv.Selected(); focusConv && m != nil {
			replyTo = m
			updateReplyBar()
			setMode(modeInsert)
		}
	case ':':
		setMode(modeCommand)
	case '/':
		setMode(modeSearch)
		if !focusConv {
			prompt.SetText(list.filter)
		}
	case 'n', 'N':
		if focusConv {
			d := 1
			if r == 'N' {
				d = -1
			}
			conv.NextMatch(d)
		}
	case 'u':
		list.ToggleUnread()
	case 'S':
		list.NextSort()
		flash("chats sorted by " + list.sortBy.String() + " · S changes")
	case '?':
		showHelp()
	case 'y':
		if m := conv.Selected(); focusConv && m != nil {
			copyText(m.Text, "message copied")
		}
	case 'Y':
		if m := conv.Selected(); focusConv && m != nil {
			copyText(m.ContactId, "sender id copied")
		} else if current.Id != "" {
			copyText(current.Id, "chat id copied")
		}
	case 'o':
		messageCommand("open")
	case 'd':
		messageCommand("download")
	case 's':
		messageCommand("show")
	case 'K':
		messageCommand("info")
		right.SwitchToPage("log")
	case 'x':
		if m := conv.Selected(); focusConv && m != nil {
			if pendingX {
				pendingX = false
				messageCommand("revoke")
			} else {
				pendingX = true
				flash("press x again to delete this message for everyone")
			}
		}
	default:
		return ev
	}
	refreshStatus()
	return nil
}

// ---------- chats and messages ----------

func openChat(c messages.Chat) {
	if c.Id == "" {
		return
	}
	current = c
	list.keep = c.Id
	replyTo = nil
	updateReplyBar()
	conv.SetChat(c, sessionManager.Messages(c.Id))
	head.SetChat(c)
	right.SwitchToPage("conv")
	sessionManager.CommandChannel <- messages.Command{Name: "select", Params: []string{c.Id}}
	if c.Unread > 0 {
		sessionManager.CommandChannel <- messages.Command{Name: "read"} // like WhatsApp Web
	}
	if n := len(conv.msgs); n > 0 && n < 20 {
		sessionManager.CommandChannel <- messages.Command{Name: "backlog"} // fill in older messages
	}
	setFocusConv(true)
	refreshStatus()
}

func send() {
	text := strings.TrimSpace(input.GetText())
	if text == "" || current.Id == "" {
		return
	}
	if replyTo != nil {
		sessionManager.CommandChannel <- messages.Command{Name: "reply", Params: []string{replyTo.Id, text}}
	} else {
		sessionManager.CommandChannel <- messages.Command{Name: "send", Params: []string{current.Id, text}}
	}
	input.SetText("")
	replyTo = nil
	updateReplyBar()
	conv.ClearSelection() // follow the newest message, where yours will appear
}

func messageCommand(cmd string) {
	m := conv.Selected()
	if !focusConv || m == nil {
		flash("select a message first: Tab, then j/k")
		return
	}
	sessionManager.CommandChannel <- messages.Command{Name: cmd, Params: []string{m.Id}}
}

func copyText(text, done string) {
	if err := writeClipboard(text); err != nil {
		printError(err)
		return
	}
	flash(done)
}

func updateReplyBar() {
	if replyTo == nil {
		convCol.ResizeItem(replyBar, 0, 0)
		replyBar.SetText("")
		return
	}
	who := replyTo.ContactShort
	if replyTo.FromMe {
		who = "You"
	}
	q := strings.Join(strings.Fields(replyTo.Text), " ")
	replyBar.SetText(fmt.Sprintf(" [%s]↩ %s:[-] %s  [::d]Esc cancels[::-]", "green", tview.Escape(visual(who)), tview.Escape(visual(clip(q, 60)))))
	convCol.ResizeItem(replyBar, 1, 0)
}

// updatePreview shows Persian/Arabic input shaped and in reading order
// above the input line, which cannot lay out right-to-left text itself.
func updatePreview(text string) {
	if !hasRTL(text) {
		convCol.ResizeItem(preview, 0, 0)
		preview.SetText("")
		return
	}
	convCol.ResizeItem(preview, 1, 0)
	_, _, w, _ := preview.GetInnerRect()
	if w <= 0 {
		w = 80
	}
	preview.SetText(tview.Escape(visual(tailToWidth(text, w-1))))
}

// ---------- the command line ----------

func promptDone(key tcell.Key) {
	text := strings.TrimSpace(prompt.GetText())
	m := curMode
	setMode(modeNormal)
	if key != tcell.KeyEnter {
		if m == modeSearch && !focusConv {
			list.SetFilter("")
		}
		return
	}
	if m == modeSearch {
		if focusConv {
			if n := conv.Find(text); n == 0 {
				flash("not found: " + text)
			} else {
				flash(fmt.Sprintf("%d messages match · n / N to move", n))
			}
		}
		return
	}
	runCommand(text)
}

func runCommand(line string) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return
	}
	name, params := fields[0], fields[1:]
	switch name {
	case "q", "q!", "qa", "quit", "wq", "x":
		quit()
	case "h", "help":
		showHelp()
	case "log", "messages":
		right.SwitchToPage("log")
	case "unread", "u":
		list.ToggleUnread()
	case "sort":
		if len(params) == 0 {
			list.NextSort()
		} else if m, ok := parseSort(params[0]); ok {
			list.SetSort(m)
		} else {
			flash("sort by: recent, unread or name")
			return
		}
		flash("chats sorted by " + list.sortBy.String())
	case "commands":
		printCommands()
		right.SwitchToPage("log")
	case "find":
		setFocusConv(true)
		if n := conv.Find(strings.Join(params, " ")); n == 0 {
			flash("not found")
		}
	case "sync":
		sessionManager.CommandChannel <- messages.Command{Name: name}
		right.SwitchToPage("log")
	case "search", "info", "colorlist":
		sessionManager.CommandChannel <- messages.Command{Name: name, Params: params}
		right.SwitchToPage("log")
	default:
		sessionManager.CommandChannel <- messages.Command{Name: name, Params: params}
	}
}

func quit() {
	sessionManager.Flush() // unread counts must survive the restart
	sessionManager.CommandChannel <- messages.Command{Name: "disconnect"}
	app.Stop()
}

// ---------- status line, log and help ----------

var tagRe = regexp.MustCompile(`\[[^\[\]]*\]`)

func flash(text string) {
	flashText = strings.TrimSpace(tagRe.ReplaceAllString(text, ""))
	flashUntil = time.Now().Add(6 * time.Second)
	refreshStatus()
}

func flashTicker() {
	for range time.Tick(time.Second) {
		if flashText != "" && time.Now().After(flashUntil) {
			app.QueueUpdateDraw(func() {
				flashText = ""
				refreshStatus()
			})
		}
	}
}

func refreshStatus() {
	badge := map[mode]string{
		modeNormal:  "[#1e1e2e:#a6e3a1:b] NORMAL [-:-:-]",
		modeInsert:  "[#1e1e2e:#89b4fa:b] INSERT [-:-:-]",
		modeCommand: "[#1e1e2e:#f9e2af:b] COMMAND [-:-:-]",
		modeSearch:  "[#1e1e2e:#f9e2af:b] SEARCH [-:-:-]",
	}[curMode]
	where := " [::d]no chat open[::-]"
	if current.Id != "" {
		where = " [::b]" + tview.Escape(visual(clip(chatName(current), 40))) + "[::-]"
	}
	if pendingG {
		where += " [::d]g…[::-]"
	}
	conn := "[#a6e3a1]● online[-]"
	if !connected {
		conn = "[#f38ba8]○ offline[-]"
	}
	tail := fmt.Sprintf("%s  [::d]·[::-]  %d unread chats  [::d]·  ? help  :q quit[::-] ", conn, list.UnreadChats())
	if flashText != "" {
		tail = "[#f9e2af]" + tview.Escape(flashText) + "[-]  " + tail
	}
	_, _, w, _ := status.GetInnerRect()
	left := badge + where
	gap := w - tview.TaggedStringWidth(left) - tview.TaggedStringWidth(tail)
	status.SetText(left + strings.Repeat(" ", max(1, gap)) + tail)
}

func printText(text string) {
	fmt.Fprintln(logView, text)
	flash(text)
}

func printError(err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(logView, "[#f38ba8]"+tview.Escape(err.Error())+"[-]")
	flash("error: " + err.Error())
}

func showHelp() {
	text := `[::b]watui[::-] ` + VERSION + `  ·  any key closes this

[#a6e3a1::b]Modes[-::-]
  [::b]NORMAL[::-]   move and act      [::b]i a[::-]  INSERT: type a message, [::b]Esc[::-] back
  [::b]:[::-]        COMMAND line      [::b]/[::-]    SEARCH: chat names, or messages in a chat

[#a6e3a1::b]Moving[-::-]
  [::b]j k ↓ ↑[::-]  chats or messages     [::b]gg G[::-]      first / last
  [::b]Ctrl+d/u[::-] half a page           [::b]h l Tab[::-]   chat list ⇄ conversation
  [::b]Enter[::-]    open the chat         [::b]u[::-]         unread chats only (again: all)
  [::b]n N[::-]      next / previous match [::b]Esc[::-]       clear selection, search, reply
  [::b]S[::-]        sort: recent → unread first → name (or [::b]:sort unread[::-])

[#a6e3a1::b]On a selected message[-::-]
  [::b]r[::-] reply   [::b]y[::-] copy text   [::b]Y[::-] copy sender id   [::b]o[::-] open file   [::b]d[::-] download
  [::b]s[::-] show image   [::b]gx[::-] open link   [::b]K[::-] info   [::b]xx[::-] delete for everyone

[#a6e3a1::b]Commands[-::-] [::d](a menu as you type: tab or ↑↓ choose, enter takes)[::-]
  [::b]:chat NAME[::-] open a chat   [::b]:q[::-] quit   [::b]:read[::-] mark read   [::b]:backlog[::-] older messages   [::b]:search[::-] text in all chats
  [::b]:find[::-] text in this chat   [::b]:upload :sendimage :sendvideo :sendaudio[::-] path
  [::b]:sync[::-] fetch missing history   [::b]:log[::-] app messages   [::b]:commands[::-] everything else (groups, reset, logout…)
`
	tv := tview.NewTextView().SetDynamicColors(true).SetText(text)
	tv.SetBorder(true).SetTitle(" Help ").SetBorderColor(th.accent)
	tv.SetBackgroundColor(th.bg)
	box := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).AddItem(tv, 28, 0, false).AddItem(nil, 0, 1, false), 92, 0, false).
		AddItem(nil, 0, 1, false)
	pages.AddPage("help", box, true, true)
	helpVisible = true
}

func printCommands() {
	for _, l := range []string{
		"[::b]Commands[::-] (type them after :)",
		" connect / disconnect / logout / reset   (re)connect, close, forget the login, link again",
		" backlog   load older messages of this chat",
		" read      mark this chat read",
		" sync      ask your phone for older messages of every chat (chats with no message at all need :reset)",
		" search <text>   search every loaded chat",
		" upload / sendimage / sendvideo / sendaudio <path>",
		" leave, create <user-id>… <subject>, subject <text>, add / remove / admin / removeadmin <user-id>",
		" Config file: " + config.GetConfigFilePath(),
	} {
		fmt.Fprintln(logView, l)
	}
}

// ---------- events from the session ----------

type UiHandler struct{}

func (u UiHandler) NewMessage(msg messages.Message) {
	go app.QueueUpdateDraw(func() {
		if msg.ChatId == current.Id {
			conv.Add(msg)
		}
	})
}

func (u UiHandler) NewScreen(msgs []messages.Message) {
	go app.QueueUpdateDraw(func() {
		conv.SetChat(current, msgs)
	})
}

func (u UiHandler) SetChats(chats []messages.Chat) {
	go app.QueueUpdateDraw(func() {
		list.SetChats(chats)
		for _, c := range chats {
			if c.Id == current.Id {
				current = c
				head.SetChat(c)
			}
		}
		refreshStatus()
	})
}

func (u UiHandler) PrintError(err error) {
	go app.QueueUpdateDraw(func() { printError(err) })
}

func (u UiHandler) PrintText(text string) {
	go app.QueueUpdateDraw(func() { printText(text) })
}

// PrintFile shows an image in the log with the configured show command.
func (u UiHandler) PrintFile(path string) {
	go app.QueueUpdateDraw(func() {
		parts := strings.Fields(config.Config.General.ShowCommand)
		if len(parts) == 0 {
			return
		}
		if !haveTool(parts[0]) {
			printError(fmt.Errorf("%s is not installed: install it or set show_command in watui.config", parts[0]))
			return
		}
		cmd := exec.Command(parts[0], append(parts[1:], path)...)
		stdout, err := cmd.StdoutPipe()
		if err == nil {
			if err = cmd.Start(); err == nil {
				right.SwitchToPage("log")
				go io.Copy(tview.ANSIWriter(logView), bufio.NewReader(stdout))
				return
			}
		}
		printError(err)
	})
}

func (u UiHandler) OpenFile(path string) {
	if err := openPath(path); err != nil {
		u.PrintError(err)
	}
}

func (u UiHandler) SetStatus(st messages.SessionStatus) {
	go app.QueueUpdateDraw(func() {
		connected = st.Connected
		refreshStatus()
	})
}

// GetWriter is where the session prints longer output, like the QR code
// for linking: it goes to the log, which comes to the front.
func (u UiHandler) GetWriter() io.Writer { return logWriter{} }

type logWriter struct{}

func (logWriter) Write(p []byte) (int, error) {
	n, err := logView.Write(p)
	go app.QueueUpdateDraw(func() { right.SwitchToPage("log") })
	return n, err
}
