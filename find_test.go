package main

import (
	"testing"

	"github.com/normen/whatscli/messages"
)

func TestMatchesQuery(t *testing.T) {
	if !matchesQuery("Hello World", "world") || !matchesQuery("سلام دوست من", "دوست") {
		t.Fatal("expected a match")
	}
	if matchesQuery("Hello", "") || matchesQuery("Hello", "bye") {
		t.Fatal("unexpected match")
	}
}

func TestUnreadChats(t *testing.T) {
	got := unreadChats([]messages.Chat{{Id: "a", Unread: 0}, {Id: "b", Unread: 2}, {Id: "c", Unread: 1}})
	if len(got) != 2 || got[0].Id != "b" || got[1].Id != "c" {
		t.Fatalf("got %+v", got)
	}
}

func TestClipboardNeverPanics(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("PATH", t.TempDir()) // no xclip, xsel or wl-copy
	if err := writeClipboard("x"); err == nil {
		t.Fatal("expected an error without any clipboard tool")
	}
	if _, err := readClipboard(); err == nil {
		t.Fatal("expected an error without any clipboard tool")
	}
}
