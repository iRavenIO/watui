package main

import (
	"os"
	"testing"
	"time"
)

func TestWindowTakesTheSessionFromTheBackground(t *testing.T) {
	stateDirOverride = t.TempDir()
	defer func() { stateDirOverride = "" }()
	bg, err := takeSession(false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := takeSession(false); err == nil {
		t.Fatal("two holders of the session")
	}
	// the background steps aside when asked
	go func() {
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(handoverPath()); err == nil {
				bg.Close()
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
	win, err := sessionForWindow()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(handoverPath()); err == nil {
		t.Fatal("the handover file stays")
	}
	win.Close()
	if f, err := takeSession(false); err != nil {
		t.Fatal("the session should be free once the window closes")
	} else {
		f.Close()
	}
}
