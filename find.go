package main

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/normen/whatscli/config"
	"github.com/normen/whatscli/messages"
	"github.com/rivo/tview"
)

// Unread filter and search.

var allChats []messages.Chat // the last chat list from the session
var unreadOnly bool

// matchesQuery reports whether text contains query, ignoring case.
func matchesQuery(text, query string) bool {
	return query != "" && strings.Contains(strings.ToLower(text), strings.ToLower(query))
}

// unreadChats keeps only the chats with unread messages.
func unreadChats(chats []messages.Chat) []messages.Chat {
	var out []messages.Chat
	for _, c := range chats {
		if c.Unread > 0 {
			out = append(out, c)
		}
	}
	return out
}

// handleUnreadOnly toggles the chat list between all chats and unread ones.
func handleUnreadOnly(ev *tcell.EventKey) *tcell.EventKey {
	unreadOnly = !unreadOnly
	renderChats()
	return nil
}

// handleSearch starts a search in the current chat from the input field.
func handleSearch(ev *tcell.EventKey) *tcell.EventKey {
	ResetMsgSelection()
	textInput.SetText(config.Config.General.CmdPrefix + "find ")
	app.SetFocus(textInput)
	return nil
}

// findInChat highlights every message in the open chat that contains query
// and scrolls to the latest one. Ctrl+w then up/down walks the messages.
func findInChat(query string) {
	var ids []string
	for _, m := range curRegions {
		if matchesQuery(m.Text, query) {
			ids = append(ids, m.Id)
		}
	}
	if len(ids) == 0 {
		topBar.SetText(fmt.Sprintf("[::b] no message in this chat contains %q", tview.Escape(query)))
		return
	}
	textView.Highlight(ids...)
	textView.ScrollToHighlight()
	topBar.SetText(fmt.Sprintf("[::b] %d messages contain %q[::-]  [-::d]highlighted; Esc in the input clears", len(ids), tview.Escape(query)))
}

// clearFind removes search highlights and restores the top bar.
func clearFind() {
	textView.Highlight()
	setTopBar()
}

func init() {
	messages.FormatSearchHit = func(chat string, m messages.Message) string {
		who := "Me"
		if !m.FromMe {
			who = rtlLines(m.ContactShort)
		}
		stamp := timeString(m.Timestamp)
		return "[-::d](" + stamp + ")[-::-] [" + config.Config.Colors.ListHeader + "::b]" + tview.Escape(rtlLines(chat)) +
			"[-::-] · [" + config.Config.Colors.ChatContact + "]" + tview.Escape(who) + ":[-] " + tview.Escape(rtlLines(m.Text))
	}
}
