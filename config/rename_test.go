package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateOldName(t *testing.T) {
	home := t.TempDir() + "/"
	cfg, data := filepath.Join(home, "cfg"), filepath.Join(home, "data")
	os.MkdirAll(filepath.Join(cfg, "whatscli"), 0o700)
	os.WriteFile(filepath.Join(cfg, "whatscli", "session.db"), []byte("login"), 0o600)
	os.WriteFile(filepath.Join(cfg, "whatscli", "whatscli.config"), []byte("[general]"), 0o600)
	os.MkdirAll(filepath.Join(data, "whatscli"), 0o700)
	os.WriteFile(filepath.Join(data, "whatscli", "store.json"), []byte("{}"), 0o600)

	migrateOldName(home, cfg, data, cfg) // a base may repeat (macOS: config and data are one folder)
	for p, want := range map[string]string{
		filepath.Join(cfg, "watui", "session.db"):   "login",
		filepath.Join(cfg, "watui", "watui.config"): "[general]",
		filepath.Join(data, "watui", "store.json"):  "{}",
	} {
		if b, err := os.ReadFile(p); err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", p, b, err)
		}
	}
	if _, err := os.Stat(filepath.Join(cfg, "whatscli")); !os.IsNotExist(err) {
		t.Fatal("the old folder should be gone")
	}

	// A second start, or a new folder already there: nothing moves.
	os.MkdirAll(filepath.Join(data, "whatscli"), 0o700)
	os.WriteFile(filepath.Join(data, "whatscli", "store.json"), []byte("old"), 0o600)
	migrateOldName(home, cfg, data)
	if b, _ := os.ReadFile(filepath.Join(data, "watui", "store.json")); string(b) != "{}" {
		t.Fatal("an existing watui folder must never be overwritten")
	}
}
