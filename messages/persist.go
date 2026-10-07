package messages

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/adrg/xdg"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

// The message database used to live only in memory, so every restart lost
// all unread counts: WhatsApp sends them once, in the history sync right
// after linking, and never again. Chats, contacts and recent messages are
// now kept in ~/.local/share/whatscli/store.json (readable by you only) and
// loaded on start.

const keepPerChat = 300 // newest messages kept on disk for each chat

type storedMessage struct {
	Message
	Raw []byte `json:",omitempty"` // RawMessage, so attachments still download
}

type storeFile struct {
	Version  int
	Chats    map[string]Chat
	Contacts map[string]Contact
	Messages map[string][]storedMessage
}

func storePath() (string, error) { return xdg.DataFile(filepath.Join("whatscli", "store.json")) }

// touch marks the database as changed since the last save.
func (md *MessageDatabase) touch() { atomic.StoreInt32(&md.dirty, 1) }

// Load reads the saved database, if there is one.
func (md *MessageDatabase) Load(path string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var f storeFile
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}
	md.chatLock.Lock()
	for id, c := range f.Chats {
		md.chats[id] = c
	}
	md.chatLock.Unlock()
	md.contactLock.Lock()
	for id, c := range f.Contacts {
		md.contacts[id] = c
	}
	md.contactLock.Unlock()
	md.messageLock.Lock()
	for id, msgs := range f.Messages {
		list := make([]Message, 0, len(msgs))
		for _, sm := range msgs {
			m := sm.Message
			if len(sm.Raw) > 0 {
				raw := &waProto.Message{}
				if proto.Unmarshal(sm.Raw, raw) == nil {
					m.RawMessage = raw
				}
			}
			list = append(list, m)
			md.messagesById[m.Id] = m
		}
		md.messages[id] = list
	}
	md.messageLock.Unlock()
	return nil
}

// Save writes the database atomically, keeping the newest messages per chat.
func (md *MessageDatabase) Save(path string) error {
	f := storeFile{Version: 1, Chats: map[string]Chat{}, Contacts: map[string]Contact{}, Messages: map[string][]storedMessage{}}
	md.chatLock.RLock()
	for id, c := range md.chats {
		f.Chats[id] = c
	}
	md.chatLock.RUnlock()
	md.contactLock.RLock()
	for id, c := range md.contacts {
		f.Contacts[id] = c
	}
	md.contactLock.RUnlock()
	md.messageLock.RLock()
	for id, msgs := range md.messages {
		if len(msgs) > keepPerChat {
			msgs = msgs[len(msgs)-keepPerChat:]
		}
		out := make([]storedMessage, 0, len(msgs))
		for _, m := range msgs {
			sm := storedMessage{Message: m}
			if m.RawMessage != nil {
				sm.Raw, _ = proto.Marshal(m.RawMessage)
			}
			sm.RawMessage = nil
			out = append(out, sm)
		}
		f.Messages[id] = out
	}
	md.messageLock.RUnlock()
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// saveLoop writes the database a few seconds after it changes.
func (sm *SessionManager) saveLoop(path string) {
	for range time.Tick(3 * time.Second) {
		sm.saveIfDirty(path)
	}
}

func (sm *SessionManager) saveIfDirty(path string) {
	if atomic.SwapInt32(&sm.db.dirty, 0) == 1 {
		if err := sm.db.Save(path); err != nil {
			sm.uiHandler.PrintError(err)
		}
	}
}

// Flush saves any pending changes now; call it before quitting.
func (sm *SessionManager) Flush() {
	if sm.storePath != "" {
		sm.saveIfDirty(sm.storePath)
	}
}
