package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gitlab.com/koushamad/watui/messages"
)

// The control socket lets other programs use the running watui: list
// unread chats, read a chat, send a text. It is a Unix socket in a folder
// only you can open, so only your own programs reach it. Reading never
// marks anything read.
//
//	watui unread [--json]          unread chats with their newest unread messages
//	watui chats [QUERY] [--json]   chats, newest first
//	watui read CHAT [N] [--json]   the newest N messages (20) of a chat (id or name)
//	watui send CHAT TEXT           send a text through the running watui
//
// Without a running watui, unread, chats and read use the saved store;
// send needs the running connection.

type controlRequest struct {
	Cmd   string `json:"cmd"`
	Chat  string `json:"chat,omitempty"`
	Text  string `json:"text,omitempty"`
	Query string `json:"query,omitempty"`
	N     int    `json:"n,omitempty"`
}

type controlResponse struct {
	Chats []messages.RemoteChat `json:"chats,omitempty"`
	Error string                `json:"error,omitempty"`
}

func controlSocket() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "watui", "control.sock")
}

// startControl listens on the socket while the player runs. A socket left
// by a crash is replaced; one that answers belongs to another watui, and
// then this one does without.
func startControl(sm *messages.SessionManager) {
	path := controlSocket()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	_ = os.Chmod(filepath.Dir(path), 0o700)
	if c, err := net.DialTimeout("unix", path, 300*time.Millisecond); err == nil {
		c.Close()
		return
	}
	os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return
	}
	_ = os.Chmod(path, 0o600)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveControl(sm, conn)
		}
	}()
}

func serveControl(sm *messages.SessionManager, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(45 * time.Second))
	var req controlRequest
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&req); err != nil {
		return
	}
	resp := answer(sm.DB(), req, sm)
	_ = json.NewEncoder(conn).Encode(resp)
}

// answer does one request against db; sm is nil without a connection.
func answer(db *messages.MessageDatabase, req controlRequest, sm *messages.SessionManager) controlResponse {
	switch req.Cmd {
	case "unread":
		n := req.N
		if n <= 0 {
			n = 20
		}
		return controlResponse{Chats: db.RemoteUnread(n)}
	case "chats":
		return controlResponse{Chats: db.RemoteChats(req.Query, req.N)}
	case "read":
		n := req.N
		if n <= 0 {
			n = 20
		}
		c, err := db.RemoteRead(req.Chat, n)
		if err != nil {
			return controlResponse{Error: err.Error()}
		}
		return controlResponse{Chats: []messages.RemoteChat{c}}
	case "send":
		if sm == nil {
			return controlResponse{Error: "watui is not running; open it to send"}
		}
		c, err := sm.SendTextNow(req.Chat, req.Text)
		if err != nil {
			return controlResponse{Error: err.Error()}
		}
		return controlResponse{Chats: []messages.RemoteChat{c}}
	}
	return controlResponse{Error: "unknown command " + strconv.Quote(req.Cmd)}
}

// ask sends a request to the running watui, or answers it from the saved
// store when watui is not running.
func ask(req controlRequest) (controlResponse, error) {
	conn, err := net.DialTimeout("unix", controlSocket(), time.Second)
	if err != nil {
		db, lerr := messages.LoadStore()
		if lerr != nil {
			return controlResponse{}, lerr
		}
		return answer(db, req, nil), nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return controlResponse{}, err
	}
	var resp controlResponse
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return controlResponse{}, err
	}
	return resp, nil
}

// remoteCommand runs "watui unread|chats|read|send" and reports whether
// args was one of them.
func remoteCommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	asJSON := false
	var rest []string
	for _, a := range args[1:] {
		if a == "--json" {
			asJSON = true
		} else {
			rest = append(rest, a)
		}
	}
	var req controlRequest
	switch args[0] {
	case "unread":
		req = controlRequest{Cmd: "unread"}
	case "chats":
		req = controlRequest{Cmd: "chats", Query: strings.Join(rest, " "), N: 50}
	case "read":
		if len(rest) == 0 {
			fail(errors.New("usage: watui read CHAT [N]"))
		}
		req = controlRequest{Cmd: "read", Chat: rest[0], N: 20}
		if len(rest) > 1 {
			if n, err := strconv.Atoi(rest[len(rest)-1]); err == nil {
				req.N = n
				rest = rest[:len(rest)-1]
			}
			req.Chat = strings.Join(rest, " ")
		}
	case "send":
		if len(rest) < 2 {
			fail(errors.New("usage: watui send CHAT TEXT"))
		}
		req = controlRequest{Cmd: "send", Chat: rest[0], Text: strings.Join(rest[1:], " ")}
	default:
		return false
	}
	resp, err := ask(req)
	if err != nil {
		fail(err)
	}
	if resp.Error != "" {
		fail(errors.New(resp.Error))
	}
	if asJSON {
		_ = json.NewEncoder(os.Stdout).Encode(resp.Chats)
		return true
	}
	printRemote(req.Cmd, resp.Chats)
	return true
}

func printRemote(cmd string, chats []messages.RemoteChat) {
	if len(chats) == 0 {
		if cmd == "unread" {
			fmt.Println("nothing unread")
		} else {
			fmt.Println("no chats")
		}
		return
	}
	for _, c := range chats {
		kind := ""
		if c.Group {
			kind = " (group)"
		}
		switch cmd {
		case "chats":
			fmt.Printf("%s%s  %s  unread %d  %s\n", c.Name, kind, c.ID, c.Unread, when(c.Last))
			continue
		case "send":
			fmt.Printf("sent to %s%s\n", c.Name, kind)
			continue
		}
		fmt.Printf("== %s%s  %s  unread %d\n", c.Name, kind, c.ID, c.Unread)
		for _, m := range c.Messages {
			fmt.Printf("  %s  %s: %s\n", when(m.Time), m.From, strings.ReplaceAll(m.Text, "\n", " / "))
		}
	}
}

func when(unix int64) string {
	if unix <= 0 {
		return ""
	}
	t := time.Unix(unix, 0)
	if time.Since(t) < 20*time.Hour {
		return t.Format("15:04")
	}
	return t.Format("01-02 15:04")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "watui:", err)
	os.Exit(1)
}
