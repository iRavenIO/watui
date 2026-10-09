package messages

import (
	"strings"
	"testing"
)

func remoteDB() *MessageDatabase {
	md := &MessageDatabase{}
	md.Init()
	md.AddChat(Chat{Id: "111@s.whatsapp.net", Name: "Mom", LastMessage: 300})
	md.AddChat(Chat{Id: "222@g.us", Name: "Family", IsGroup: true, LastMessage: 200})
	md.AddChat(Chat{Id: "333@s.whatsapp.net", Name: "Momo Shop", LastMessage: 100})
	md.AddMessage(Message{Id: "a", ChatId: "111@s.whatsapp.net", ContactName: "Mom", Text: "old", Timestamp: 100}, false)
	md.AddMessage(Message{Id: "b", ChatId: "111@s.whatsapp.net", ContactName: "Mom", Text: "Are you coming Sunday?", Timestamp: 300, Unread: true}, true)
	md.AddMessage(Message{Id: "c", ChatId: "222@g.us", ContactName: "Ali", Kind: MessageKindImage, Timestamp: 200, Unread: true}, true)
	md.AddMessage(Message{Id: "d", ChatId: "111@s.whatsapp.net", FromMe: true, Text: "mine", Timestamp: 250}, false)
	return md
}

func TestRemoteUnread(t *testing.T) {
	md := remoteDB()
	got := md.RemoteUnread(10)
	if len(got) != 2 || got[0].Name != "Mom" || !got[1].Group {
		t.Fatalf("unread chats, newest first: %+v", got)
	}
	if len(got[0].Messages) != 1 || got[0].Messages[0].Text != "Are you coming Sunday?" {
		t.Fatalf("Mom's unread: %+v", got[0].Messages)
	}
	if got[1].Messages[0].Text != "[image]" || got[1].Messages[0].From != "Ali" {
		t.Fatalf("a photo should read as [image] from Ali: %+v", got[1].Messages)
	}
	// reading over the socket marks nothing read
	if c, _ := md.ResolveChat("Mom"); c.Unread == 0 {
		t.Fatal("RemoteUnread marked a chat read")
	}
}

func TestResolveChat(t *testing.T) {
	md := remoteDB()
	if c, err := md.ResolveChat("mom"); err != nil || c.Id != "111@s.whatsapp.net" {
		t.Fatalf("an exact name wins over a partial one: %+v %v", c, err)
	}
	if c, err := md.ResolveChat("fam"); err != nil || c.Name != "Family" {
		t.Fatalf("one partial match: %+v %v", c, err)
	}
	if _, err := md.ResolveChat("mo"); err == nil || !strings.Contains(err.Error(), "several") {
		t.Fatalf("two partial matches must not guess: %v", err)
	}
	if c, err := md.ResolveChat("333@s.whatsapp.net"); err != nil || c.Name != "Momo Shop" {
		t.Fatalf("by id: %+v %v", c, err)
	}
	if _, err := md.ResolveChat("nobody"); err == nil {
		t.Fatal("no match must be an error")
	}
}

func TestRemoteRead(t *testing.T) {
	md := remoteDB()
	c, err := md.RemoteRead("Mom", 2)
	if err != nil || len(c.Messages) != 2 || c.Messages[1].Text != "Are you coming Sunday?" || c.Messages[0].From != "me" {
		t.Fatalf("newest two, oldest first: %+v %v", c.Messages, err)
	}
}
