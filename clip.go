package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/zyedidia/clipboard"
)

// The clipboard library only knows xclip, xsel and termux and panics when
// none is installed, which took the whole app down on Wayland. Use wl-copy
// and wl-paste there, and never let a missing tool crash anything.

func onWayland(tool string) bool {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return false
	}
	_, err := exec.LookPath(tool)
	return err == nil
}

func writeClipboard(text string) (err error) {
	if onWayland("wl-copy") {
		cmd := exec.Command("wl-copy")
		cmd.Stdin = strings.NewReader(text)
		return cmd.Run()
	}
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("clipboard copy is unavailable: %v", rec)
		}
	}()
	return clipboard.WriteAll(text, "clipboard")
}

func readClipboard() (clip string, err error) {
	if onWayland("wl-paste") {
		out, err := exec.Command("wl-paste", "--no-newline").Output()
		return string(out), err
	}
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("clipboard paste is unavailable: %v", rec)
		}
	}()
	return clipboard.ReadAll("clipboard")
}
