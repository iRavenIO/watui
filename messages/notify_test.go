package messages

import "testing"

func TestNotifyCommand(t *testing.T) {
	got := notifyCommand(`a "b"`, `c\d`)
	if got[0] != "osascript" || got[len(got)-2] != `a "b"` || got[len(got)-1] != `c\d` {
		t.Errorf("text must be passed as plain arguments: %q", got)
	}
}
