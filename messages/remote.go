package messages

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

// What the control socket offers to other programs (an assistant, a
// script): read chats without marking anything read, and send a text
// through the running connection.

// RemoteMessage is one message as the control socket shows it.
type RemoteMessage struct {
	From   string `json:"from"`
	Text   string `json:"text"`
	Time   int64  `json:"time"`
	FromMe bool   `json:"from_me,omitempty"`
}

// RemoteChat is a chat with some of its messages.
type RemoteChat struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Group    bool            `json:"group,omitempty"`
	Unread   int             `json:"unread"`
	Last     int64           `json:"last"`
	Messages []RemoteMessage `json:"messages,omitempty"`
}

func remoteMessage(m Message) RemoteMessage {
	text := m.Text
	if m.Kind != MessageKindText && m.Kind != "" {
		label := "[" + string(m.Kind)
		if m.FileName != "" {
			label += ": " + m.FileName
		}
		label += "]"
		if text != "" {
			text = label + " " + text
		} else {
			text = label
		}
	}
	from := m.ContactName
	if from == "" {
		from = m.ContactShort
	}
	if m.FromMe {
		from = "me"
	}
	return RemoteMessage{From: from, Text: text, Time: int64(m.Timestamp), FromMe: m.FromMe}
}

func (md *MessageDatabase) remoteChat(c Chat, msgs []RemoteMessage) RemoteChat {
	name := c.Name
	if name == "" {
		name = md.GetIdName(c.Id)
	}
	return RemoteChat{ID: c.Id, Name: name, Group: c.IsGroup, Unread: c.Unread, Last: c.LastMessage, Messages: msgs}
}

// RemoteUnread lists chats with unread messages, newest first, each with up
// to limit of its newest unread incoming messages. Nothing is marked read.
func (md *MessageDatabase) RemoteUnread(limit int) []RemoteChat {
	var out []RemoteChat
	for _, c := range md.GetChatIds() {
		if c.Unread <= 0 {
			continue
		}
		var msgs []RemoteMessage
		all := md.GetMessages(c.Id)
		for i := len(all) - 1; i >= 0 && len(msgs) < limit; i-- {
			if m := all[i]; !m.FromMe && (m.Unread || len(msgs) < c.Unread) {
				msgs = append([]RemoteMessage{remoteMessage(m)}, msgs...)
			}
		}
		out = append(out, md.remoteChat(c, msgs))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Last > out[j].Last })
	return out
}

// RemoteChats lists chats whose name contains query (all when empty),
// newest first.
func (md *MessageDatabase) RemoteChats(query string, limit int) []RemoteChat {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []RemoteChat
	for _, c := range md.GetChatIds() {
		rc := md.remoteChat(c, nil)
		if q != "" && !strings.Contains(strings.ToLower(rc.Name), q) && !strings.Contains(c.Id, q) {
			continue
		}
		out = append(out, rc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Last > out[j].Last })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// ResolveChat finds one chat by id or by name: an exact name first, then a
// single partial match. Several matches is an error that names them.
func (md *MessageDatabase) ResolveChat(ref string) (Chat, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return Chat{}, errors.New("no chat given")
	}
	chats := md.GetChatIds()
	for _, c := range chats {
		if c.Id == ref {
			return c, nil
		}
	}
	low := strings.ToLower(ref)
	var exact, partial []Chat
	for _, c := range chats {
		name := c.Name
		if name == "" {
			name = md.GetIdName(c.Id)
		}
		switch n := strings.ToLower(name); {
		case n == low:
			exact = append(exact, c)
		case strings.Contains(n, low):
			partial = append(partial, c)
		}
	}
	pick := exact
	if len(pick) == 0 {
		pick = partial
	}
	switch len(pick) {
	case 1:
		return pick[0], nil
	case 0:
		return Chat{}, fmt.Errorf("no chat matches %q", ref)
	}
	var names []string
	for i, c := range pick {
		if i == 6 {
			names = append(names, "...")
			break
		}
		names = append(names, md.remoteChat(c, nil).Name+" ("+c.Id+")")
	}
	return Chat{}, fmt.Errorf("%q matches several chats: %s; use the id", ref, strings.Join(names, ", "))
}

// RemoteRead is the newest n messages of one chat. Nothing is marked read.
func (md *MessageDatabase) RemoteRead(ref string, n int) (RemoteChat, error) {
	c, err := md.ResolveChat(ref)
	if err != nil {
		return RemoteChat{}, err
	}
	all := md.GetMessages(c.Id)
	if n > 0 && len(all) > n {
		all = all[len(all)-n:]
	}
	msgs := make([]RemoteMessage, 0, len(all))
	for _, m := range all {
		msgs = append(msgs, remoteMessage(m))
	}
	return md.remoteChat(c, msgs), nil
}

// DB gives the control socket the message database.
func (sm *SessionManager) DB() *MessageDatabase { return sm.db }

// SendTextNow sends a text to the chat ref (an id or a name) and waits for
// WhatsApp to take it. It returns the chat it went to.
func (sm *SessionManager) SendTextNow(ref, text string) (RemoteChat, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return RemoteChat{}, errors.New("nothing to send")
	}
	c, err := sm.db.ResolveChat(ref)
	if err != nil {
		return RemoteChat{}, err
	}
	if sm.client == nil || !sm.client.IsConnected() {
		return RemoteChat{}, errors.New("not connected to WhatsApp")
	}
	receiver, err := types.ParseJID(c.Id)
	if err != nil {
		return RemoteChat{}, fmt.Errorf("invalid JID: %v", err)
	}
	raw := &waProto.Message{Conversation: proto.String(text)}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	sm.lastSent = time.Now()
	resp, err := sm.client.SendMessage(ctx, receiver, raw)
	if err != nil {
		return RemoteChat{}, fmt.Errorf("failed to send message: %v", err)
	}
	newMsg := sm.outgoingMessageFromSendResponse(resp, c.Id, raw, MessageKindText, text, "", "")
	sm.db.AddMessage(newMsg, false)
	if sm.currentReceiver == c.Id {
		sm.uiHandler.NewMessage(newMsg)
	}
	sm.uiHandler.SetChats(sm.db.GetChatIds())
	return sm.db.remoteChat(c, []RemoteMessage{remoteMessage(newMsg)}), nil
}

// LoadStore reads watui's saved database without connecting, for reading
// chats while watui is not running.
func LoadStore() (*MessageDatabase, error) {
	md := &MessageDatabase{}
	md.Init()
	path, err := storePath()
	if err != nil {
		return nil, err
	}
	return md, md.Load(path)
}
