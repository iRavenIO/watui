package messages

import "testing"

func TestAddMessageAndMarkChatRead(t *testing.T) {
	db := &MessageDatabase{}
	db.Init()

	first := Message{
		Id:           "msg-1",
		ChatId:       "123@s.whatsapp.net",
		ContactId:    "123@s.whatsapp.net",
		ContactName:  "Alice",
		ContactShort: "Alice",
		Timestamp:    100,
		Text:         "hello",
		Kind:         MessageKindText,
	}
	second := Message{
		Id:           "msg-2",
		ChatId:       "123@s.whatsapp.net",
		ContactId:    "123@s.whatsapp.net",
		ContactName:  "Alice",
		ContactShort: "Alice",
		Timestamp:    101,
		Text:         "[IMAGE]",
		Kind:         MessageKindImage,
	}

	if !db.AddMessage(first, false) {
		t.Fatal("expected first message to be new")
	}
	if !db.AddMessage(second, true) {
		t.Fatal("expected second message to be new")
	}

	msgs := db.GetMessages(first.ChatId)
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Id != "msg-1" || msgs[1].Id != "msg-2" {
		t.Fatalf("messages not sorted by timestamp: %#v", msgs)
	}

	chats := db.GetChatIds()
	if len(chats) != 1 {
		t.Fatalf("expected 1 chat, got %d", len(chats))
	}
	if chats[0].Unread != 1 {
		t.Fatalf("expected unread count 1, got %d", chats[0].Unread)
	}

	cleared := db.MarkChatRead(first.ChatId)
	if len(cleared) != 1 || cleared[0].Id != "msg-2" {
		t.Fatalf("expected msg-2 to be cleared, got %#v", cleared)
	}

	chats = db.GetChatIds()
	if chats[0].Unread != 0 {
		t.Fatalf("expected unread count 0 after mark read, got %d", chats[0].Unread)
	}
}

func TestUpdateChatUnreadMarksLatestIncomingMessages(t *testing.T) {
	db := &MessageDatabase{}
	db.Init()

	for idx := 0; idx < 4; idx++ {
		db.AddMessage(Message{
			Id:           string(rune('a' + idx)),
			ChatId:       "group@g.us",
			SenderId:     "user@s.whatsapp.net",
			ContactId:    "user@s.whatsapp.net",
			ContactName:  "User",
			ContactShort: "User",
			Timestamp:    uint64(idx + 1),
			FromMe:       idx == 0,
			Text:         "payload",
			Kind:         MessageKindText,
		}, false)
	}

	db.UpdateChatUnread("group@g.us", 2)

	msgs := db.GetMessages("group@g.us")
	unread := 0
	for _, msg := range msgs {
		if msg.Unread {
			unread++
		}
	}
	if unread != 2 {
		t.Fatalf("expected 2 unread messages, got %d", unread)
	}
}

func TestSearch(t *testing.T) {
	db := MessageDatabase{}
	db.Init()
	db.AddMessage(Message{Id: "1", ChatId: "a", Text: "Hello there", Timestamp: 1}, false)
	db.AddMessage(Message{Id: "2", ChatId: "b", Text: "سلام دوست من", Timestamp: 3}, false)
	db.AddMessage(Message{Id: "3", ChatId: "b", Text: "HELLO again", Timestamp: 2}, false)
	got := db.Search("hello")
	if len(got) != 2 || got[0].Id != "3" || got[1].Id != "1" {
		t.Fatalf("got %+v", got)
	}
	if got := db.Search("دوست"); len(got) != 1 || got[0].Id != "2" {
		t.Fatalf("persian search: %+v", got)
	}
	if got := db.Search(""); len(got) != 0 {
		t.Fatal("empty query must find nothing")
	}
}

func TestPersistRoundTrip(t *testing.T) {
	db := MessageDatabase{}
	db.Init()
	db.AddChat(Chat{Id: "a@s.whatsapp.net", Name: "Ali", Unread: 5, LastMessage: 9}) // + the new message below = 6
	db.AddMessage(Message{Id: "m1", ChatId: "a@s.whatsapp.net", Text: "سلام", Timestamp: 9}, true)
	path := t.TempDir() + "/store.json"
	if err := db.Save(path); err != nil {
		t.Fatal(err)
	}
	back := MessageDatabase{}
	back.Init()
	if err := back.Load(path); err != nil {
		t.Fatal(err)
	}
	chats := back.GetChatIds()
	if len(chats) != 1 || chats[0].Unread != 6 || chats[0].Name != "Ali" {
		t.Fatalf("chats after reload: %+v", chats)
	}
	if msgs := back.GetMessages("a@s.whatsapp.net"); len(msgs) != 1 || msgs[0].Text != "سلام" || !msgs[0].Unread {
		t.Fatalf("messages after reload: %+v", msgs)
	}
}

func TestMarkMessagesRead(t *testing.T) {
	db := MessageDatabase{}
	db.Init()
	db.AddChat(Chat{Id: "c", Unread: 40}) // count from history sync, most messages never loaded
	db.AddMessage(Message{Id: "1", ChatId: "c", Timestamp: 1}, true)
	db.AddMessage(Message{Id: "2", ChatId: "c", Timestamp: 2}, true)
	db.MarkMessagesRead("c", []string{"1"})
	if u := db.GetChatIds()[0].Unread; u != 1 {
		t.Fatalf("after reading one of two: unread %d, want 1", u)
	}
	db.MarkMessagesRead("c", []string{"2"})
	if u := db.GetChatIds()[0].Unread; u != 0 {
		t.Fatalf("after reading the newest: unread %d, want 0", u)
	}
	db.SetChatMarkedUnread("c", true)
	if u := db.GetChatIds()[0].Unread; u != 1 {
		t.Fatalf("marked unread: %d, want 1", u)
	}
}

func TestMergeChat(t *testing.T) {
	db := MessageDatabase{}
	db.Init()
	db.AddChat(Chat{Id: "31600@s.whatsapp.net", Name: "Sam", LastMessage: 10})
	db.AddMessage(Message{Id: "1", ChatId: "31600@s.whatsapp.net", Text: "hi Sam", FromMe: true, Timestamp: 10}, false)
	db.AddChat(Chat{Id: "987@lid", Name: "Sam", LastMessage: 20})
	db.AddMessage(Message{Id: "2", ChatId: "987@lid", ContactId: "987@lid", Text: "hey!", Timestamp: 20}, true)
	db.MergeChat("987@lid", "31600@s.whatsapp.net")
	chats := db.GetChatIds()
	if len(chats) != 1 || chats[0].Id != "31600@s.whatsapp.net" || chats[0].Unread != 1 || chats[0].LastMessage != 20 {
		t.Fatalf("chats after merge: %+v", chats)
	}
	msgs := db.GetMessages("31600@s.whatsapp.net")
	if len(msgs) != 2 || msgs[1].Id != "2" || msgs[1].ChatId != "31600@s.whatsapp.net" {
		t.Fatalf("messages after merge: %+v", msgs)
	}
}
