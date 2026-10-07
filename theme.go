package main

import (
	"os"
	"path/filepath"
	"regexp"

	"github.com/gdamore/tcell/v2"
)

// Colours follow the current Omarchy theme when there is one, with
// WhatsApp's green for unread badges and your own messages.

type theme struct {
	bg, fg, dim, muted, sel, accent, green, yellow, red, outBubble, inBubble tcell.Color
}

var th = loadTheme()

func loadTheme() theme {
	hex := map[string]string{
		"background": "#1e1e2e", "foreground": "#cdd6f4", "dark_foreground": "#6c7086",
		"muted": "#585b70", "lighter_background": "#313244", "accent": "#89b4fa",
		"green": "#a6e3a1", "yellow": "#f9e2af", "red": "#f38ba8",
	}
	if data, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".local/state/omarchy/current/theme/colors.toml")); err == nil {
		re := regexp.MustCompile(`(?m)^\s*(\w+)\s*=\s*"(#[0-9a-fA-F]{6})"`)
		for _, m := range re.FindAllStringSubmatch(string(data), -1) {
			if _, ok := hex[m[1]]; ok {
				hex[m[1]] = m[2]
			}
		}
	}
	c := func(k string) tcell.Color { return tcell.GetColor(hex[k]) }
	return theme{
		bg: c("background"), fg: c("foreground"), dim: c("dark_foreground"), muted: c("muted"),
		sel: c("lighter_background"), accent: c("accent"), green: c("green"), yellow: c("yellow"), red: c("red"),
		outBubble: c("green"), inBubble: c("muted"),
	}
}

func (t theme) style() tcell.Style { return tcell.StyleDefault.Background(t.bg).Foreground(t.fg) }
