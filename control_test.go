package main

import (
	"testing"

	"gitlab.com/koushamad/watui/messages"
)

// Without a running connection, reading works from the store and sending
// says watui must be open.
func TestAnswerWithoutConnection(t *testing.T) {
	md := &messages.MessageDatabase{}
	md.Init()
	md.AddChat(messages.Chat{Id: "1@s.whatsapp.net", Name: "Sara", Unread: 1, LastMessage: 5})
	md.AddMessage(messages.Message{Id: "x", ChatId: "1@s.whatsapp.net", ContactName: "Sara", Text: "hi", Timestamp: 5, Unread: true}, true)

	if r := answer(md, controlRequest{Cmd: "unread"}, nil); len(r.Chats) != 1 || r.Chats[0].Messages[0].Text != "hi" {
		t.Fatalf("unread: %+v", r)
	}
	if r := answer(md, controlRequest{Cmd: "read", Chat: "sara", N: 5}, nil); r.Error != "" || len(r.Chats) != 1 {
		t.Fatalf("read: %+v", r)
	}
	if r := answer(md, controlRequest{Cmd: "send", Chat: "Sara", Text: "yo"}, nil); r.Error == "" {
		t.Fatal("send without a connection must fail")
	}
	if r := answer(md, controlRequest{Cmd: "nope"}, nil); r.Error == "" {
		t.Fatal("unknown command accepted")
	}
}
