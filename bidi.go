package main

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// Terminals such as foot neither join Persian/Arabic letters nor lay out
// right-to-left text, so whatscli prepares it itself: visual() (rtl.go)
// shapes the letters and puts each line in display order.

// rtlLines turns each line of s into display order.
func rtlLines(s string) string {
	if !hasRTL(s) {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = visual(l)
	}
	return strings.Join(lines, "\n")
}

// wrapRTL word-wraps text to width columns in reading order, then puts every
// line in display order. Wrapping must come first: if the terminal wrapped
// an already reversed line, the end of the sentence would show up on top.
func wrapRTL(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		cur := ""
		for _, w := range strings.Fields(para) {
			try := w
			if cur != "" {
				try = cur + " " + w
			}
			if cur != "" && runewidth.StringWidth(try) > width {
				out = append(out, visual(cur))
				cur = w
				continue
			}
			cur = try
		}
		out = append(out, visual(cur))
	}
	return out
}

// tailToWidth keeps the end of s that fits in width columns, so a preview of
// what is being typed always shows the latest words.
func tailToWidth(s string, width int) string {
	rs := []rune(s)
	for len(rs) > 0 && runewidth.StringWidth(string(rs)) > width {
		rs = rs[1:]
	}
	return string(rs)
}
