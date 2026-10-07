package main

import (
	"reflect"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func tools(names ...string) toolFinder {
	return func(n string) bool {
		for _, x := range names {
			if x == n {
				return true
			}
		}
		return false
	}
}

func TestClipboardTools(t *testing.T) {
	cp, pa := clipboardTools("darwin", env(nil), tools("pbcopy", "pbpaste"))
	if !reflect.DeepEqual(cp, []string{"pbcopy"}) || !reflect.DeepEqual(pa, []string{"pbpaste"}) {
		t.Errorf("darwin: %v %v", cp, pa)
	}
	if cp, _ := clipboardTools("darwin", env(nil), tools()); cp != nil {
		t.Errorf("darwin without tools: %v", cp)
	}
	wl := env(map[string]string{"WAYLAND_DISPLAY": "wayland-1", "DISPLAY": ":0"})
	cp, pa = clipboardTools("linux", wl, tools("wl-copy", "wl-paste", "xclip"))
	if cp[0] != "wl-copy" || pa[0] != "wl-paste" {
		t.Errorf("wayland: %v %v", cp, pa)
	}
	x := env(map[string]string{"DISPLAY": ":0"})
	if cp, _ := clipboardTools("linux", x, tools("wl-copy", "wl-paste", "xclip")); cp[0] != "xclip" {
		t.Errorf("x11 xclip: %v", cp)
	}
	if cp, _ := clipboardTools("linux", x, tools("xsel")); cp[0] != "xsel" {
		t.Errorf("x11 xsel: %v", cp)
	}
	if cp, pa := clipboardTools("linux", env(nil), tools("xclip")); cp != nil || pa != nil {
		t.Errorf("no session must give nothing: %v %v", cp, pa)
	}
}

func TestOpenCommand(t *testing.T) {
	if got := openCommand("darwin", tools("open", "xdg-open")); !reflect.DeepEqual(got, []string{"open"}) {
		t.Errorf("darwin: %v", got)
	}
	if got := openCommand("linux", tools("open", "xdg-open")); !reflect.DeepEqual(got, []string{"xdg-open"}) {
		t.Errorf("linux: %v", got)
	}
	if got := openCommand("linux", tools()); got != nil {
		t.Errorf("missing: %v", got)
	}
}

func TestSixelTerminal(t *testing.T) {
	for _, c := range []struct {
		goos, prog string
		want       bool
	}{
		{"darwin", "iTerm.app", true},
		{"darwin", "WezTerm", true},
		{"darwin", "Apple_Terminal", false},
		{"linux", "iTerm.app", false},
	} {
		if got := sixelTerminal(c.goos, env(map[string]string{"TERM_PROGRAM": c.prog})); got != c.want {
			t.Errorf("%s %s = %v", c.goos, c.prog, got)
		}
	}
}
