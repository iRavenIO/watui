package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/adrg/xdg"
	"github.com/gdamore/tcell/v2"
	"github.com/normen/whatscli/messages"
	"github.com/rivo/tview"
)

// ChatList is the left column, laid out like WhatsApp Web: picture, name,
// time of the last message, a line of it, and a green unread badge.

const rowH = 3 // two lines of text and a gap

type ChatList struct {
	*tview.Box
	all        []messages.Chat
	shown      []messages.Chat
	sel        int
	top        int
	unreadOnly bool
	sortBy     sortMode
	filter     string
	keep       string // the open chat, shown even without messages
	focused    bool
}

func NewChatList() *ChatList {
	l := &ChatList{Box: tview.NewBox(), sortBy: loadSort()}
	l.SetBackgroundColor(th.bg)
	return l
}

func (l *ChatList) SetChats(chats []messages.Chat) {
	cur := l.Current().Id
	l.all = chats
	l.apply()
	l.SelectId(cur)
}

// sortMode is how the chat list is ordered; S cycles through them.
type sortMode int

const (
	sortRecent sortMode = iota // newest activity first, like WhatsApp
	sortUnread                 // chats with unread messages on top
	sortName                   // A to Z
	sortModes
)

func (m sortMode) String() string {
	return [...]string{"recent", "unread first", "name"}[m]
}

func parseSort(s string) (sortMode, bool) {
	switch s {
	case "recent", "time", "r":
		return sortRecent, true
	case "unread", "u":
		return sortUnread, true
	case "name", "az", "n":
		return sortName, true
	}
	return 0, false
}

func (l *ChatList) SetSort(m sortMode) { l.sortBy = m; l.apply(); saveSort(m) }
func (l *ChatList) NextSort()          { l.SetSort((l.sortBy + 1) % sortModes) }

// sorted orders chats by the mode; ties keep the most recent first.
func sorted(chats []messages.Chat, m sortMode) []messages.Chat {
	out := append([]messages.Chat(nil), chats...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch m {
		case sortUnread:
			if (a.Unread > 0) != (b.Unread > 0) {
				return a.Unread > 0
			}
		case sortName:
			return strings.ToLower(chatName(a)) < strings.ToLower(chatName(b))
		}
		return a.LastMessage > b.LastMessage
	})
	return out
}

func sortFile() string {
	p, _ := xdg.ConfigFile("whatscli/sort")
	return p
}

func loadSort() sortMode {
	data, err := os.ReadFile(sortFile())
	if err != nil {
		return sortRecent
	}
	m, _ := parseSort(strings.TrimSpace(string(data)))
	return m
}

func saveSort(m sortMode) {
	if p := sortFile(); p != "" {
		os.WriteFile(p, []byte([...]string{"recent", "unread", "name"}[m]+"\n"), 0o600)
	}
}

// apply recomputes the visible chats from the sort, the unread toggle and
// the filter.
func (l *ChatList) apply() {
	l.shown = l.shown[:0]
	for _, c := range sorted(l.all, l.sortBy) {
		// Like WhatsApp Web, the list holds conversations; contacts you
		// never wrote to only turn up when you search for them.
		if l.filter == "" && c.LastMessage == 0 && c.Unread == 0 && c.Id != l.keep {
			continue
		}
		if l.unreadOnly && c.Unread == 0 {
			continue
		}
		if l.filter != "" && !matchesQuery(chatName(c), l.filter) {
			continue
		}
		l.shown = append(l.shown, c)
	}
	l.clamp()
}

func (l *ChatList) SetFilter(f string)          { l.filter = f; l.sel = 0; l.apply() }
func (l *ChatList) ToggleUnread()               { l.unreadOnly = !l.unreadOnly; l.apply() }
func (l *ChatList) Move(d int)                  { l.sel += d; l.clamp() }
func (l *ChatList) First()                      { l.sel = 0; l.clamp() }
func (l *ChatList) Last()                       { l.sel = len(l.shown) - 1; l.clamp() }
func (l *ChatList) pageSize() int               { _, _, _, h := l.GetInnerRect(); return max(1, (h-2)/rowH) }
func (l *ChatList) Focus(func(tview.Primitive)) { l.focused = true }
func (l *ChatList) Blur()                       { l.focused = false }

func (l *ChatList) Current() messages.Chat {
	if l.sel >= 0 && l.sel < len(l.shown) {
		return l.shown[l.sel]
	}
	return messages.Chat{}
}

func (l *ChatList) SelectId(id string) {
	for i, c := range l.shown {
		if c.Id == id {
			l.sel = i
			break
		}
	}
	l.clamp()
}

func (l *ChatList) clamp() {
	if l.sel >= len(l.shown) {
		l.sel = len(l.shown) - 1
	}
	if l.sel < 0 {
		l.sel = 0
	}
}

func (l *ChatList) UnreadChats() int {
	n := 0
	for _, c := range l.all {
		if c.Unread > 0 {
			n++
		}
	}
	return n
}

func chatName(c messages.Chat) string {
	if c.Name != "" {
		return c.Name
	}
	return strings.TrimSuffix(strings.TrimSuffix(c.Id, messages.GROUPSUFFIX), messages.CONTACTSUFFIX)
}

// whenShort is the time of a chat's last message the way WhatsApp shows it.
func whenShort(unix int64, now time.Time) string {
	if unix <= 0 {
		return ""
	}
	t := time.Unix(unix, 0)
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return t.Format("15:04")
	case now.Sub(t) < 48*time.Hour && now.AddDate(0, 0, -1).Day() == d1:
		return "Yesterday"
	case now.Sub(t) < 7*24*time.Hour:
		return t.Format("Monday")
	default:
		return t.Format("02/01/2006")
	}
}

// lastLine is one line of the chat's last message.
func lastLine(c messages.Chat) string {
	if sessionManager == nil {
		return ""
	}
	msgs := sessionManager.Messages(c.Id)
	if len(msgs) == 0 {
		return ""
	}
	m := msgs[len(msgs)-1]
	text := strings.Join(strings.Fields(m.Text), " ")
	switch {
	case m.FromMe:
		text = "You: " + text
	case c.IsGroup && m.ContactShort != "":
		text = m.ContactShort + ": " + text
	}
	return text
}

// drawPlaceholder stands in for a missing picture: a plain grey person or
// group icon, no coloured block.
func drawPlaceholder(s tcell.Screen, x, y, w, h int, c messages.Chat) {
	icon := "\U000F0004"
	if c.IsGroup {
		icon = "\U000F0849"
	}
	put(s, x+(w-1)/2, y+(h-1)/2, x+w, icon, th.style().Foreground(th.muted))
}

// avatarColor gives every group member's name its own steady colour.
func avatarColor(id string) tcell.Color {
	palette := []tcell.Color{th.accent, th.green, th.yellow, th.red, tcell.GetColor("#cba6f7"), tcell.GetColor("#94e2d5")}
	h := 0
	for _, r := range id {
		h = h*31 + int(r)
	}
	if h < 0 {
		h = -h
	}
	return palette[h%len(palette)]
}

func (l *ChatList) Draw(s tcell.Screen) {
	l.DrawForSubclass(s, l)
	x, y, w, h := l.GetInnerRect()
	base := th.style()
	dim := base.Foreground(th.dim)

	// Search line, or what is being filtered.
	switch {
	case l.filter != "":
		put(s, x+1, y, x+w, " "+visual(l.filter), base.Foreground(th.yellow))
	case l.unreadOnly:
		put(s, x+1, y, x+w, fmt.Sprintf(" Unread chats (%d)", len(l.shown)), base.Foreground(th.green).Bold(true))
	default:
		put(s, x+1, y, x+w, " Search: press /", dim)
	}
	if l.filter == "" {
		label := "⇅ " + l.sortBy.String() + " "
		put(s, x+w-width(label), y, x+w, label, dim)
	}
	fill(s, x, y+1, w, '─', base.Foreground(th.muted))

	rows := max(1, (h-2)/rowH)
	if l.sel < l.top {
		l.top = l.sel
	}
	if l.sel >= l.top+rows {
		l.top = l.sel - rows + 1
	}
	if len(l.shown) == 0 {
		msg := "No chats yet"
		if l.unreadOnly {
			msg = "No unread chats  (u shows all)"
		}
		put(s, x+2, y+3, x+w, msg, dim)
		return
	}
	aw := avatarCols(2)
	now := time.Now()
	for i := 0; i < rows && l.top+i < len(l.shown); i++ {
		c := l.shown[l.top+i]
		ry := y + 2 + i*rowH
		row := base
		if l.top+i == l.sel {
			bg := th.sel
			if !l.focused {
				bg = th.bg
			}
			row = base.Background(bg)
			for r := 0; r < 2; r++ {
				fill(s, x, ry+r, w, ' ', row)
			}
			if l.focused {
				put(s, x, ry, x+1, "▌", row.Foreground(th.accent))
				put(s, x, ry+1, x+1, "▌", row.Foreground(th.accent))
			}
		}
		if !avatarSpot(x+1, ry, aw, 2, c.Id) {
			drawPlaceholder(s, x+1, ry, aw, 2, c)
		}
		tx := x + aw + 2
		// First line: name and time.
		when := whenShort(c.LastMessage, now)
		whenSt := row.Foreground(th.dim)
		if c.Unread > 0 {
			whenSt = row.Foreground(th.green)
		}
		put(s, x+w-width(when)-1, ry, x+w, when, whenSt)
		nameSt := row.Foreground(th.fg)
		if c.Unread > 0 {
			nameSt = nameSt.Bold(true)
		}
		icon := "" // WhatsApp Web shows no icon next to the name
		put(s, tx, ry, x+w-width(when)-2, icon+visual(clip(chatName(c), x+w-width(when)-2-tx-width(icon))), nameSt)
		// Second line: the last message and the badge.
		badge := ""
		if c.Unread > 0 {
			badge = fmt.Sprintf(" %d ", c.Unread)
			put(s, x+w-width(badge)-1, ry+1, x+w, badge, tcell.StyleDefault.Background(th.green).Foreground(th.bg).Bold(true))
		}
		end := x + w - width(badge) - 2
		put(s, tx, ry+1, end, visual(clip(lastLine(c), end-tx)), row.Foreground(th.dim))
	}
}
