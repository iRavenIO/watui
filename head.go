package main

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/normen/whatscli/messages"
	"github.com/rivo/tview"
)

// ChatHeader sits above the conversation: picture, name, and what kind of
// chat it is, with a line under it.
type ChatHeader struct {
	*tview.Box
	chat messages.Chat
}

func NewChatHeader() *ChatHeader {
	h := &ChatHeader{Box: tview.NewBox()}
	h.SetBackgroundColor(th.bg)
	return h
}

func (h *ChatHeader) SetChat(c messages.Chat) { h.chat = c }

func (h *ChatHeader) Draw(s tcell.Screen) {
	h.DrawForSubclass(s, h)
	x, y, w, ht := h.GetInnerRect()
	if ht < 4 {
		return
	}
	base := th.style()
	fill(s, x, y+3, w, '─', base.Foreground(th.muted))
	c := h.chat
	if c.Id == "" {
		put(s, x+2, y+1, x+w, "WhatsCLI", base.Bold(true))
		return
	}
	aw := avatarCols(3)
	if !avatarSpot(x+1, y, aw, 3, c.Id) {
		drawPlaceholder(s, x+1, y, aw, 3, c)
	}
	tx := x + aw + 3
	put(s, tx, y, x+w, visual(clip(chatName(c), x+w-tx)), base.Bold(true))
	kind := "\U000F0004 contact"
	if c.IsGroup {
		kind = "\U000F0849 group"
	} else if strings.HasSuffix(c.Id, messages.CONTACTSUFFIX) {
		kind += " · +" + strings.TrimSuffix(c.Id, messages.CONTACTSUFFIX)
	}
	put(s, tx, y+1, x+w, kind, base.Foreground(th.dim))
	if c.Unread > 0 {
		put(s, tx, y+2, x+w, fmt.Sprintf("%d unread", c.Unread), base.Foreground(th.green))
	}
}
