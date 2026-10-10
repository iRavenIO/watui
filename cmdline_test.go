package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"gitlab.com/koushamad/tuikit/cmdline"

	"gitlab.com/koushamad/watui/messages"
)

func TestCommandLineSuggestions(t *testing.T) {
	list = NewChatList()
	list.SetChats([]messages.Chat{
		{Id: "1", Name: "Ali Rezaei", Unread: 2, LastMessage: 5},
		{Id: "2", Name: "Family", IsGroup: true, LastMessage: 4},
		{Id: "3", Name: "Sara Ali", LastMessage: 3},
	})
	l := cmdline.New("")
	p := cmdProvider{}
	l.Open("", p)
	for _, r := range "ch" {
		l.Key(teaKey(tcell.NewEventKey(tcell.KeyRune, r, 0)), p)
	}
	if len(l.Menu) != 1 || l.Menu[0].Label != "chat" {
		t.Fatalf("menu %+v", l.Menu)
	}
	l.Key(teaKey(tcell.NewEventKey(tcell.KeyTab, 0, 0)), p)
	if !strings.Contains(l.Hint(), "chat NAME") {
		t.Fatalf("hint %q", l.Hint())
	}
	for _, r := range "ali" {
		l.Key(teaKey(tcell.NewEventKey(tcell.KeyRune, r, 0)), p)
	}
	if len(l.Menu) != 2 || l.Menu[0].Label != "Ali Rezaei" || l.Menu[1].Label != "Sara Ali" {
		t.Fatalf("chats: %+v", l.Menu)
	}
	l.Key(teaKey(tcell.NewEventKey(tcell.KeyTab, 0, 0)), p)   // chooses the first
	l.Key(teaKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0)), p) // takes it
	res, line := l.Key(teaKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0)), p)
	if res != cmdline.Run || line != `chat "Ali Rezaei"` || l.Picked["Ali Rezaei"] != "1" {
		t.Fatalf("%v %q %v", res, line, l.Picked)
	}

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "photo.jpg"), nil, 0o600)
	os.Mkdir(filepath.Join(dir, "docs"), 0o700)
	got := fileSuggestions(dir + "/")
	if len(got) != 2 || got[0].Label != "docs/" || got[1].Label != "photo.jpg" {
		t.Fatalf("files: %+v", got)
	}
}

func TestCommandLineIsDrawn(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(80, 20)
	list = NewChatList()
	cmdLine = cmdline.New("")
	cmdLine.Open("", cmdProvider{})
	curMode = modeCommand
	defer func() { curMode = modeNormal }()
	paintCmdline(s)
	var b strings.Builder
	for y := 0; y < 20; y++ {
		for x := 0; x < 80; x++ {
			r, _, _, _ := s.GetContent(x, y)
			b.WriteRune(r)
		}
		b.WriteByte('\n')
	}
	out := b.String()
	if !strings.Contains(out, "a command: chat") || !strings.Contains(out, "chat") || !strings.Contains(out, "\n:") {
		t.Fatalf("screen:\n%s", out)
	}
}
