package main

import (
	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

// put draws text from x on row y, never past maxX, and returns where it
// stopped. Text must already be in display order (see visual()).
func put(s tcell.Screen, x, y, maxX int, text string, st tcell.Style) int {
	for _, r := range text {
		w := runewidth.RuneWidth(r)
		if w == 0 {
			continue
		}
		if x+w > maxX {
			break
		}
		s.SetContent(x, y, r, nil, st)
		for i := 1; i < w; i++ {
			s.SetContent(x+i, y, ' ', nil, st)
		}
		x += w
	}
	return x
}

// fill paints a run of cells with one rune.
func fill(s tcell.Screen, x, y, w int, r rune, st tcell.Style) {
	for i := 0; i < w; i++ {
		s.SetContent(x+i, y, r, nil, st)
	}
}

// width is the display width of text.
func width(text string) int { return runewidth.StringWidth(text) }

// clip cuts text to at most w columns, ending in … when it had to cut.
func clip(text string, w int) string {
	if w <= 0 {
		return ""
	}
	if width(text) <= w {
		return text
	}
	return runewidth.Truncate(text, w, "…")
}
