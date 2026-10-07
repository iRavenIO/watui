package messages

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/adrg/xdg"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// Profile pictures are fetched once and kept for a day in
// ~/.cache/whatscli/avatars, so switching chats stays fast.

const avatarMaxAge = 24 * time.Hour

// ErrNoAvatar means the chat has no profile picture, or it is hidden.
var ErrNoAvatar = errors.New("no profile picture")

var avatarHTTP = &http.Client{Timeout: 15 * time.Second}

func avatarPath(chatID string) (string, error) {
	name := strings.NewReplacer("@", "_", "/", "_", ":", "_").Replace(chatID) + ".jpg"
	return xdg.CacheFile(filepath.Join("whatscli", "avatars", name))
}

// Avatar returns the path of the chat's profile picture, downloading it when
// it is missing or older than a day.
func (sm *SessionManager) Avatar(chatID string) (string, error) {
	path, err := avatarPath(chatID)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(path); err == nil && time.Since(st.ModTime()) < avatarMaxAge {
		if st.Size() == 0 {
			return "", ErrNoAvatar // remembered: this chat has none
		}
		return path, nil
	}
	client := sm.client
	if client == nil || !client.IsConnected() {
		return "", errors.New("not connected")
	}
	jid, err := types.ParseJID(chatID)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	info, err := client.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{Preview: false})
	if info == nil || info.URL == "" {
		if err == nil || errors.Is(err, whatsmeow.ErrProfilePictureNotSet) || errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized) {
			os.WriteFile(path, nil, 0o600)
			return "", ErrNoAvatar
		}
		return "", err
	}
	resp, err := avatarHTTP.Get(info.URL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("profile picture download: " + resp.Status)
	}
	tmp := path + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	f.Close()
	return path, os.Rename(tmp, path)
}
