package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/normen/whatscli/messages"
)

func TestParseDA1(t *testing.T) {
	for _, c := range []struct {
		in          string
		sixel, done bool
	}{
		{"\x1b[?62;4;22c", true, true},
		{"\x1b[?62;22c", false, true},
		{"\x1b[?62;4", false, false},
	} {
		if s, d := parseDA1([]byte(c.in)); s != c.sixel || d != c.done {
			t.Errorf("parseDA1(%q) = %v,%v", c.in, s, d)
		}
	}
}

func TestCircleAvatar(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for i := range src.Pix {
		src.Pix[i] = 200
	}
	got := circle(src, 60, nil)
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(30, 30).A == 0 {
		t.Fatal("expected transparent corners and an opaque centre")
	}
	bg := color.NRGBA{1, 2, 3, 255}
	if c := circle(src, 60, bg).NRGBAAt(0, 0); c != bg {
		t.Fatalf("corner should take the background, got %v", c)
	}
}

func TestWhenShort(t *testing.T) {
	now := time.Date(2026, 10, 7, 15, 0, 0, 0, time.Local)
	cases := map[time.Time]string{
		time.Date(2026, 10, 7, 9, 5, 0, 0, time.Local):  "09:05",
		time.Date(2026, 10, 6, 22, 0, 0, 0, time.Local): "Yesterday",
		time.Date(2026, 10, 3, 10, 0, 0, 0, time.Local): "Saturday",
		time.Date(2026, 8, 1, 10, 0, 0, 0, time.Local):  "01/08/2026",
	}
	for at, want := range cases {
		if got := whenShort(at.Unix(), now); got != want {
			t.Errorf("whenShort(%v) = %q, want %q", at, got, want)
		}
	}
	if whenShort(0, now) != "" {
		t.Error("no time should give no label")
	}
}

func TestChatListFilters(t *testing.T) {
	l := NewChatList()
	l.SetChats([]messages.Chat{
		{Id: "1", Name: "Ali", Unread: 2, LastMessage: 5},
		{Id: "2", Name: "Family", IsGroup: true, LastMessage: 4},
		{Id: "3", Name: "علی رضایی", Unread: 1, LastMessage: 3},
		{Id: "4", Name: "Never wrote"},
	})
	if len(l.shown) != 3 || l.UnreadChats() != 2 {
		t.Fatalf("shown %d unread %d", len(l.shown), l.UnreadChats())
	}
	l.ToggleUnread()
	if len(l.shown) != 2 {
		t.Fatalf("unread only: %d", len(l.shown))
	}
	l.ToggleUnread()
	l.SetFilter("علی")
	if len(l.shown) != 1 || l.Current().Id != "3" {
		t.Fatalf("persian filter: %+v", l.shown)
	}
	l.SetFilter("")
	l.Last()
	l.Move(5)
	if l.Current().Id != "3" {
		t.Fatal("moving past the end should stay on the last chat")
	}
}

func TestBubbles(t *testing.T) {
	c := NewConversation()
	c.SetChat(messages.Chat{Id: "x"}, []messages.Message{
		{Id: "a", Text: "hello there", Timestamp: uint64(time.Now().Unix())},
		{Id: "b", Text: "سلام، خوبی؟", FromMe: true, Status: messages.StatusRead, Timestamp: uint64(time.Now().Unix())},
	})
	lines := c.layout(60)
	if !strings.Contains(lines[0].segs[0].text, "Today") {
		t.Fatalf("first line should be the day: %q", lines[0].segs[0].text)
	}
	var theirs, mine []cline
	for _, l := range lines {
		switch l.msg {
		case 0:
			theirs = append(theirs, l)
		case 1:
			mine = append(mine, l)
		}
	}
	if theirs[0].segs[0].x != 1 {
		t.Fatal("their bubble should start on the left")
	}
	top := mine[0].segs[0]
	if top.x+width(top.text) != 59 {
		t.Fatalf("my bubble should end at the right edge, ends at %d", top.x+width(top.text))
	}
	body := mine[1].segs[1].text
	if body != visual("سلام، خوبی؟") {
		t.Fatalf("persian body not shaped: %q", body)
	}
	foot := mine[len(mine)-1]
	if !strings.Contains(foot.segs[2].text, "✓✓") {
		t.Fatal("read message should show two ticks")
	}
	for _, l := range lines {
		for _, sg := range l.segs {
			if sg.x+width(sg.text) > 60 {
				t.Fatalf("segment past the width: %+v", sg)
			}
		}
	}
}

func TestFindAndMatches(t *testing.T) {
	c := NewConversation()
	c.SetChat(messages.Chat{Id: "x"}, []messages.Message{
		{Id: "1", Text: "pizza tonight?"}, {Id: "2", Text: "ok"}, {Id: "3", Text: "Pizza was great"},
	})
	if n := c.Find("pizza"); n != 2 || c.Selected().Id != "3" {
		t.Fatalf("find: %d, selected %v", n, c.Selected())
	}
	c.NextMatch(1)
	if c.Selected().Id != "1" {
		t.Fatalf("n should go to the older match, got %s", c.Selected().Id)
	}
	c.ClearSelection()
	if c.Selected() != nil {
		t.Fatal("selection should be cleared")
	}
}

func TestWrapPlain(t *testing.T) {
	got := wrapPlain("one two three four five", 9)
	if strings.Join(got, "|") != "one two|three|four five" {
		t.Fatalf("got %q", got)
	}
	long := wrapPlain(strings.Repeat("x", 25), 10)
	for _, l := range long {
		if width(l) > 10 {
			t.Fatalf("long word not broken: %q", long)
		}
	}
}

func TestSortModes(t *testing.T) {
	chats := []messages.Chat{
		{Id: "1", Name: "Zara", LastMessage: 30},
		{Id: "2", Name: "Ali", LastMessage: 10, Unread: 3},
		{Id: "3", Name: "mina", LastMessage: 20, Unread: 1},
	}
	ids := func(cs []messages.Chat) string {
		out := ""
		for _, c := range cs {
			out += c.Id
		}
		return out
	}
	if got := ids(sorted(chats, sortRecent)); got != "132" {
		t.Fatalf("recent: %s", got)
	}
	if got := ids(sorted(chats, sortUnread)); got != "321" {
		t.Fatalf("unread first: %s", got)
	}
	if got := ids(sorted(chats, sortName)); got != "231" {
		t.Fatalf("name: %s", got)
	}
	if m, ok := parseSort("unread"); !ok || m != sortUnread {
		t.Fatal("parseSort unread")
	}
}

func TestContactsOnlyWhenSearched(t *testing.T) {
	l := NewChatList()
	l.SetChats([]messages.Chat{{Id: "1", Name: "Ali", LastMessage: 5}, {Id: "2", Name: "Bahar"}})
	if len(l.shown) != 1 {
		t.Fatalf("contacts without messages should be hidden: %+v", l.shown)
	}
	l.SetFilter("bah")
	if len(l.shown) != 1 || l.Current().Id != "2" {
		t.Fatalf("search should find the contact: %+v", l.shown)
	}
}

// newestVisible draws the conversation and reports whether text shows.
func newestVisible(t *testing.T, c *Conversation, text string) bool {
	t.Helper()
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()
	scr.SetSize(80, 14)
	c.SetRect(0, 0, 80, 14)
	c.Draw(scr)
	scr.Show()
	cells, w, h := scr.GetContents()
	for y := 0; y < h; y++ {
		var sb strings.Builder
		for x := 0; x < w; x++ {
			if len(cells[y*w+x].Runes) > 0 {
				sb.WriteRune(cells[y*w+x].Runes[0])
			}
		}
		if strings.Contains(sb.String(), text) {
			return true
		}
	}
	return false
}

func TestNewMessagesScrollIntoView(t *testing.T) {
	c := NewConversation()
	var msgs []messages.Message
	for i := 0; i < 20; i++ {
		msgs = append(msgs, messages.Message{Id: fmt.Sprint(i), Text: fmt.Sprint("old message ", i), Timestamp: uint64(time.Now().Unix())})
	}
	c.SetChat(messages.Chat{Id: "x"}, msgs)
	newestVisible(t, c, "")
	c.Last() // the newest message selected (after G, or the old send)
	c.Add(messages.Message{Id: "sent", Text: "my new message", FromMe: true, Timestamp: uint64(time.Now().Unix())})
	if !newestVisible(t, c, "my new message") {
		t.Fatal("a message you send must scroll into view")
	}
	c.Add(messages.Message{Id: "reply", Text: "their reply", Timestamp: uint64(time.Now().Unix())})
	if !newestVisible(t, c, "their reply") {
		t.Fatal("a reply must scroll into view")
	}
	// Reading older messages: a new one must not yank the view away.
	c.First()
	c.Add(messages.Message{Id: "later", Text: "while reading", Timestamp: uint64(time.Now().Unix())})
	if newestVisible(t, c, "while reading") {
		t.Fatal("while reading old messages the view should stay put")
	}
}
