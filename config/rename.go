package config

import (
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
)

// The app was called whatscli. On the first start under its new name its
// folders move over once, so the login, chats and settings carry on.
func MigrateOldName() {
	migrateOldName(GetHomeDir(), xdg.ConfigHome, xdg.DataHome, xdg.CacheHome)
}

func migrateOldName(home string, bases ...string) {
	for _, base := range bases {
		old, now := filepath.Join(base, "whatscli"), filepath.Join(base, "watui")
		if _, err := os.Stat(old); err != nil {
			continue // nothing old here (or this base was already done)
		}
		if _, err := os.Stat(now); err == nil {
			continue // the new folder exists: never mix the two
		}
		os.Rename(old, now)
	}
	// The settings file inside the config folder had the old name too.
	if len(bases) > 0 {
		dir := filepath.Join(bases[0], "watui")
		if _, err := os.Stat(filepath.Join(dir, "watui.config")); os.IsNotExist(err) {
			os.Rename(filepath.Join(dir, "whatscli.config"), filepath.Join(dir, "watui.config"))
		}
	}
	if _, err := os.Stat(home + ".watui.session"); os.IsNotExist(err) {
		os.Rename(home+".whatscli.session", home+".watui.session")
	}
}
