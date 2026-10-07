package main

import (
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
	"github.com/normen/whatscli/messages"
	"github.com/rivo/tview"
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

func TestMessageStringPersian(t *testing.T) {
	textView = tview.NewTextView()
	textView.SetRect(0, 0, 60, 20)
	msg := messages.Message{Id: "1", Text: "سلام، خوبی؟ این یک پیام طولانی فارسی است که باید شکسته شود", ContactShort: "علی", Timestamp: 1700000000}
	out := getTextMessageString(&msg)
	if !strings.Contains(out, visual("علی")+":") {
		t.Fatalf("contact name not shaped: %q", out)
	}
	if strings.Contains(out, "سلام") {
		t.Fatalf("raw unshaped text left in output: %q", out)
	}
	if !strings.Contains(out, "\n") {
		t.Fatalf("long Persian message was not wrapped: %q", out)
	}
	latin := messages.Message{Id: "2", Text: "plain [text]", ContactShort: "Bob", Timestamp: 1700000000}
	if out := getTextMessageString(&latin); !strings.Contains(out, "Bob: [-::-]plain [text[]") {
		t.Fatalf("latin message changed: %q", out)
	}
}

func TestPreview(t *testing.T) {
	gridLayout = tview.NewGrid()
	preview = tview.NewTextView()
	preview.SetRect(0, 0, 40, 1)
	updatePreview("سلام")
	if preview.GetText(true) != visual("سلام") {
		t.Fatalf("preview = %q", preview.GetText(true))
	}
	updatePreview("hello")
	if preview.GetText(true) != "" {
		t.Fatalf("preview should be empty for latin input")
	}
}
