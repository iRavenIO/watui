package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Everything that depends on the operating system lives behind small pure
// functions that take the OS name, the environment and a tool lookup, so the
// choices can be tested on any machine.

type toolFinder func(name string) bool

func haveTool(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// clipboardTools picks the programs used to copy and paste, nil when the
// system has none. macOS always ships pbcopy and pbpaste. On Linux the
// Wayland tools win when a Wayland session is running, then xclip, then xsel.
func clipboardTools(goos string, getenv func(string) string, have toolFinder) (copyCmd, pasteCmd []string) {
	if goos == "darwin" {
		if have("pbcopy") && have("pbpaste") {
			return []string{"pbcopy"}, []string{"pbpaste"}
		}
		return nil, nil
	}
	if getenv("WAYLAND_DISPLAY") != "" && have("wl-copy") && have("wl-paste") {
		return []string{"wl-copy"}, []string{"wl-paste", "--no-newline"}
	}
	if getenv("DISPLAY") != "" {
		if have("xclip") {
			return []string{"xclip", "-in", "-selection", "clipboard"}, []string{"xclip", "-out", "-selection", "clipboard"}
		}
		if have("xsel") {
			return []string{"xsel", "--input", "--clipboard"}, []string{"xsel", "--output", "--clipboard"}
		}
	}
	return nil, nil
}

func clipboardHint(goos string) string {
	if goos == "darwin" {
		return "pbcopy and pbpaste were not found"
	}
	return "install wl-clipboard (Wayland) or xclip / xsel (X11)"
}

func writeClipboard(text string) error {
	cp, _ := clipboardTools(runtime.GOOS, os.Getenv, haveTool)
	if cp == nil {
		return fmt.Errorf("clipboard is unavailable: %s", clipboardHint(runtime.GOOS))
	}
	cmd := exec.Command(cp[0], cp[1:]...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func readClipboard() (string, error) {
	_, pa := clipboardTools(runtime.GOOS, os.Getenv, haveTool)
	if pa == nil {
		return "", fmt.Errorf("clipboard is unavailable: %s", clipboardHint(runtime.GOOS))
	}
	out, err := exec.Command(pa[0], pa[1:]...).Output()
	return string(out), err
}

// openCommand is the program that opens a file or link with the default
// application: open on macOS, xdg-open elsewhere. nil when it is missing.
func openCommand(goos string, have toolFinder) []string {
	tool := "xdg-open"
	if goos == "darwin" {
		tool = "open"
	}
	if have(tool) {
		return []string{tool}
	}
	return nil
}

func openPath(path string) error {
	oc := openCommand(runtime.GOOS, haveTool)
	if oc == nil {
		return fmt.Errorf("cannot open %s: no opener found (xdg-open on Linux, open on macOS)", path)
	}
	cmd := exec.Command(oc[0], append(oc[1:], path)...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap it, so no zombie is left behind
	return nil
}

// sixelTerminal reports terminals known to draw Sixel graphics on macOS,
// which do not always answer the DA1 query or report a pixel size.
func sixelTerminal(goos string, getenv func(string) string) bool {
	if goos != "darwin" {
		return false
	}
	switch getenv("TERM_PROGRAM") {
	case "iTerm.app", "WezTerm":
		return true
	}
	return false
}
