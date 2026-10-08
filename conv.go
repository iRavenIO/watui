package main

import (
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gitlab.com/koushamad/watui/messages"
)

// Conversation draws the open chat as message bubbles: theirs on the left,
// yours on the right, a line per day, time and ticks under each bubble.

type seg struct {
	x    int
	text string
	st   tcell.Style
}

type cline struct {
	segs []seg
	msg  int // index of the message this line belongs to, -1 for none
}

type Conversation struct {
	*tview.Box
	chat    messages.Chat
	msgs    []messages.Message
	sel     int // selected message, -1 for none
	top     int
	follow  bool // keep the newest message in view
	query   string
	matches []int
	focused bool
}

func NewConversation() *Conversation {
	c := &Conversation{Box: tview.NewBox(), sel: -1, follow: true}
	c.SetBackgroundColor(th.bg)
	return c
}

func (c *Conversation) Focus(func(tview.Primitive)) { c.focused = true }
func (c *Conversation) Blur()                       { c.focused = false }

// SetChat shows a chat's messages from the newest.
func (c *Conversation) SetChat(chat messages.Chat, msgs []messages.Message) {
	if chat.Id != c.chat.Id {
		c.sel, c.follow, c.query, c.matches = -1, true, "", nil
	}
	c.chat, c.msgs = chat, msgs
	if c.sel >= len(msgs) {
		c.sel = len(msgs) - 1
	}
}

// Add shows a new message. When the view was following the newest message
// (you were at the bottom, or just sent something), it keeps following, so
// the new one comes into view.
func (c *Conversation) Add(m messages.Message) {
	for i := range c.msgs {
		if c.msgs[i].Id == m.Id {
			c.msgs[i] = m
			return
		}
	}
	if c.follow && c.sel == len(c.msgs)-1 {
		c.sel = -1 // the newest was selected: keep following, not that one
	}
	c.msgs = append(c.msgs, m)
}

func (c *Conversation) Selected() *messages.Message {
	if c.sel >= 0 && c.sel < len(c.msgs) {
		return &c.msgs[c.sel]
	}
	return nil
}

// Move walks the selection; starting with no selection begins at the newest.
func (c *Conversation) Move(d int) {
	if len(c.msgs) == 0 {
		return
	}
	if c.sel < 0 {
		c.sel = len(c.msgs) - 1
		if d > 0 {
			return
		}
		d++
	}
	c.sel = max(0, min(len(c.msgs)-1, c.sel+d))
	c.follow = c.sel == len(c.msgs)-1
}

func (c *Conversation) First() {
	if len(c.msgs) > 0 {
		c.sel, c.follow = 0, false
	}
}

func (c *Conversation) Last() {
	c.sel = len(c.msgs) - 1
	c.follow = true
}

func (c *Conversation) ClearSelection() {
	c.sel, c.query, c.matches, c.follow = -1, "", nil, true
}

// Find selects the newest message containing query and returns the count.
func (c *Conversation) Find(query string) int {
	c.query, c.matches = query, nil
	for i, m := range c.msgs {
		if matchesQuery(m.Text, query) {
			c.matches = append(c.matches, i)
		}
	}
	if len(c.matches) > 0 {
		c.sel = c.matches[len(c.matches)-1]
		c.follow = false
	}
	return len(c.matches)
}

// NextMatch moves to the next (d=1) or previous (d=-1) match, older first
// like Vim's n after a backward search.
func (c *Conversation) NextMatch(d int) {
	if len(c.matches) == 0 {
		return
	}
	at := -1
	for i, m := range c.matches {
		if m == c.sel {
			at = i
		}
	}
	at = (at - d + len(c.matches)) % len(c.matches)
	c.sel = c.matches[at]
	c.follow = false
}

func matchesQuery(text, query string) bool {
	return query != "" && strings.Contains(strings.ToLower(text), strings.ToLower(query))
}

// dayLabel is the separator text for a day.
func dayLabel(t, now time.Time) string {
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return "Today"
	}
	yd := now.AddDate(0, 0, -1)
	if y, m, d := yd.Date(); y == y1 && m == m1 && d == d1 {
		return "Yesterday"
	}
	if now.Sub(t) < 7*24*time.Hour {
		return t.Format("Monday")
	}
	return t.Format("2 January 2006")
}

// wrapPlain word-wraps left-to-right text, breaking words longer than w.
func wrapPlain(text string, w int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		cur := ""
		for _, word := range strings.Fields(para) {
			for width(word) > w {
				if cur != "" {
					out, cur = append(out, cur), ""
				}
				part := clip(word, w)
				part = strings.TrimSuffix(part, "…")
				if part == "" {
					break
				}
				out = append(out, part)
				word = strings.TrimPrefix(word, part)
			}
			switch {
			case cur == "":
				cur = word
			case width(cur+" "+word) <= w:
				cur += " " + word
			default:
				out, cur = append(out, cur), word
			}
		}
		out = append(out, cur)
	}
	return out
}

type bodyLine struct {
	text string
	rtl  bool
	st   tcell.Style
}

// bubble lays out one message; x is where its left edge goes.
func (c *Conversation) bubble(i int, w int) []cline {
	m := c.msgs[i]
	base := th.style()
	maxInner := max(16, w*70/100-4)
	var body []bodyLine
	if c.chat.IsGroup && !m.FromMe && m.ContactShort != "" {
		body = append(body, bodyLine{visual(clip(m.ContactShort, maxInner)), false, base.Foreground(avatarColor(m.SenderId)).Bold(true)})
	}
	if m.Forwarded {
		body = append(body, bodyLine{"↪ Forwarded", false, base.Foreground(th.dim).Italic(true)})
	}
	if m.QuotedText != "" {
		q := strings.Join(strings.Fields(m.QuotedText), " ")
		if m.QuotedFrom != "" {
			q = m.QuotedFrom + ": " + q
		}
		body = append(body, bodyLine{"▎" + visual(clip(q, maxInner-1)), false, base.Foreground(th.dim)})
	}
	text := m.Text
	if text == "" && m.FileName != "" {
		text = "📎 " + m.FileName
	}
	if hasRTL(text) {
		for _, l := range wrapRTL(text, maxInner) {
			body = append(body, bodyLine{l, true, base})
		}
	} else {
		for _, l := range wrapPlain(text, maxInner) {
			body = append(body, bodyLine{l, false, base})
		}
	}

	footer := time.Unix(int64(m.Timestamp), 0).Format("15:04")
	ticks, tickSt := "", base.Foreground(th.dim)
	if m.FromMe {
		switch m.Status {
		case messages.StatusSent:
			ticks = " ✓"
		case messages.StatusDelivered:
			ticks = " ✓✓"
		case messages.StatusRead:
			ticks, tickSt = " ✓✓", base.Foreground(th.accent)
		}
	}
	inner := width(footer + ticks)
	for _, b := range body {
		inner = max(inner, width(b.text))
	}
	bw := inner + 4
	x := 1
	border := base.Foreground(th.inBubble)
	if m.FromMe {
		x = w - 1 - bw
		border = base.Foreground(th.outBubble)
	}
	for _, mi := range c.matches {
		if mi == i {
			border = base.Foreground(th.yellow)
		}
	}
	if i == c.sel {
		border = base.Foreground(th.accent).Bold(true)
	}

	var out []cline
	out = append(out, cline{[]seg{{x, "╭" + strings.Repeat("─", bw-2) + "╮", border}}, i})
	for _, b := range body {
		pad := 0
		if b.rtl {
			pad = inner - width(b.text) // Persian sits on the right
		}
		out = append(out, cline{[]seg{
			{x, "│", border},
			{x + 2 + pad, b.text, b.st},
			{x + bw - 1, "│", border},
		}, i})
	}
	dashes := bw - 2 - width(footer+ticks) - 2
	out = append(out, cline{[]seg{
		{x, "╰" + strings.Repeat("─", max(0, dashes)) + " ", border},
		{x + 1 + max(0, dashes) + 1, footer, base.Foreground(th.dim)},
		{x + 1 + max(0, dashes) + 1 + width(footer), ticks, tickSt},
		{x + bw - 2, " ╯", border},
	}, i})
	return out
}

// layout turns the messages into screen lines for a width.
func (c *Conversation) layout(w int) []cline {
	var lines []cline
	now := time.Now()
	lastDay := ""
	for i, m := range c.msgs {
		day := dayLabel(time.Unix(int64(m.Timestamp), 0), now)
		if day != lastDay {
			label := " " + day + " "
			side := max(2, (w-width(label))/2-1)
			lines = append(lines, cline{[]seg{{1, strings.Repeat("─", side) + label + strings.Repeat("─", side), th.style().Foreground(th.muted)}}, -1})
			lastDay = day
		}
		lines = append(lines, c.bubble(i, w)...)
	}
	return lines
}

func (c *Conversation) Draw(s tcell.Screen) {
	c.DrawForSubclass(s, c)
	x, y, w, h := c.GetInnerRect()
	if w < 20 || h < 5 {
		return
	}
	// Keep the newest message clear of where you type: a gap and a line.
	fill(s, x, y+h-1, w, '─', th.style().Foreground(th.muted))
	h -= 2
	if c.chat.Id == "" {
		msg := "Select a chat:  j/k to move, Enter to open"
		put(s, x+max(0, (w-width(msg))/2), y+h/2, x+w, msg, th.style().Foreground(th.dim))
		return
	}
	lines := c.layout(w)
	if len(c.msgs) == 0 {
		msg := "No messages loaded yet:  :backlog loads older ones"
		put(s, x+max(0, (w-width(msg))/2), y+h/2, x+w, msg, th.style().Foreground(th.dim))
		return
	}
	maxTop := max(0, len(lines)-h)
	if c.follow {
		c.top = maxTop
	}
	if c.sel >= 0 {
		first, last := -1, -1
		for i, l := range lines {
			if l.msg == c.sel {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		if first >= 0 {
			if last >= c.top+h {
				c.top = last - h + 1
			}
			if first < c.top {
				c.top = first
			}
		}
	}
	c.top = max(0, min(c.top, maxTop))
	pad := max(0, h-len(lines)) // few messages sit at the bottom, like WhatsApp
	for i := 0; i+pad < h && c.top+i < len(lines); i++ {
		for _, sg := range lines[c.top+i].segs {
			put(s, x+sg.x, y+pad+i, x+w, sg.text, sg.st)
		}
	}
	if c.top > 0 {
		put(s, x+w-2, y, x+w, "▲", th.style().Foreground(th.dim))
	}
	if c.top < maxTop {
		put(s, x+w-2, y+h-1, x+w, "▼", th.style().Foreground(th.dim))
	}
}
