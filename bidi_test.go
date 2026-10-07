package main

import (
	"testing"

	"github.com/mattn/go-runewidth"
)

func TestWrapRTL(t *testing.T) {
	text := "سلام دوست من امروز هوا خیلی خوب است بیا برویم بیرون"
	lines := wrapRTL(text, 16)
	if len(lines) < 3 {
		t.Fatalf("expected several lines, got %q", lines)
	}
	for _, l := range lines {
		if runewidth.StringWidth(l) > 16 {
			t.Fatalf("line wider than 16: %q", l)
		}
	}
	// The first line holds the first words, in display order.
	if lines[0] != visual("سلام دوست من") {
		t.Fatalf("first line = %q, want the opening words", lines[0])
	}
	if got := wrapRTL("hello", 16); len(got) != 1 || got[0] != "hello" {
		t.Fatalf("latin text changed: %q", got)
	}
}

func TestTailToWidth(t *testing.T) {
	if got := tailToWidth("abcdefgh", 3); got != "fgh" {
		t.Fatalf("got %q", got)
	}
	if got := tailToWidth("abc", 10); got != "abc" {
		t.Fatalf("got %q", got)
	}
}
