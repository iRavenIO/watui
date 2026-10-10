package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gitlab.com/koushamad/tuikit/notify"

	"gitlab.com/koushamad/watui/config"
	"gitlab.com/koushamad/watui/messages"
)

// The background: "watui serve" keeps the WhatsApp connection with no
// window, so messages come in (and are told, with the notify setting)
// while watui is closed. WhatsApp allows one connection, so one process
// holds it: whoever has the session lock. The window asks the background
// to step aside (a handover file), takes the lock, and lets it go when it
// closes; the background (a service started again by its supervisor)
// waits for the lock and connects again.

// stateDirOverride is for the tests (xdg reads the folders once, at start).
var stateDirOverride string

func stateDir() string {
	if stateDirOverride != "" {
		return stateDirOverride
	}
	return filepath.Dir(config.GetConfigFilePath())
}

func sessionLockPath() string { return filepath.Join(stateDir(), "session.lock") }
func handoverPath() string    { return filepath.Join(stateDir(), "handover") }

// takeSession locks the session; with wait it blocks until it can.
func takeSession(wait bool) (*os.File, error) {
	f, err := os.OpenFile(sessionLockPath(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// sessionForWindow: the window's turn. A background that holds the
// session is asked to step aside; the window waits for it a little.
func sessionForWindow() (*os.File, error) {
	if f, err := takeSession(false); err == nil {
		return f, nil
	}
	_ = os.WriteFile(handoverPath(), []byte(fmt.Sprint(os.Getpid())), 0o600)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if f, err := takeSession(false); err == nil {
			os.Remove(handoverPath())
			return f, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	os.Remove(handoverPath())
	return nil, errors.New("another watui window holds the WhatsApp session; close it first")
}

// serve is "watui serve".
func serve() error {
	config.MigrateOldName()
	config.InitConfig()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Fprintln(os.Stderr, "watui serve: waiting for the session")
	lock, err := takeSessionCtx(ctx)
	if err != nil {
		return nil // stopped while waiting
	}
	defer lock.Close()
	os.Remove(handoverPath())
	sm := &messages.SessionManager{}
	sm.Init(headless{})
	sm.Incoming = func(m messages.Message) { tellIncoming(sm, m) }
	if err := sm.StartManager(); err != nil {
		return err
	}
	startControl(sm)
	fmt.Fprintln(os.Stderr, "watui serve: connected; messages are told to", notifySetting())
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			sm.Flush()
			return nil
		case <-tick.C:
			if _, err := os.Stat(handoverPath()); err == nil {
				fmt.Fprintln(os.Stderr, "watui serve: the window takes the session")
				sm.Flush()
				sm.CommandChannel <- messages.Command{Name: "disconnect"}
				time.Sleep(time.Second)
				return nil
			}
		}
	}
}

func takeSessionCtx(ctx context.Context) (*os.File, error) {
	for {
		if f, err := takeSession(false); err == nil {
			return f, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func notifySetting() string {
	if s := strings.TrimSpace(config.Config.General.Notify); s != "" {
		return s
	}
	return "off"
}

// tellIncoming hands a new message to the notify setting.
func tellIncoming(sm *messages.SessionManager, m messages.Message) {
	setting := notifySetting()
	if !notify.On(setting) {
		return
	}
	who := m.ContactShort
	if who == "" {
		who = m.ContactName
	}
	if who == "" {
		who = "someone"
	}
	where := ""
	if strings.HasSuffix(m.ChatId, messages.GROUPSUFFIX) {
		for _, c := range sm.Chats() {
			if c.Id == m.ChatId && c.Name != "" {
				where = " in " + c.Name
			}
		}
	}
	text := m.Text
	if text == "" && m.FileName != "" {
		text = "[" + m.FileName + "]"
	}
	sender := m.SenderId
	if sender == "" {
		sender = m.ChatId
	}
	ev := notify.Event{Source: "watui", Kind: "message", ID: m.Id, Title: "WhatsApp message from " + who + where + ".",
		Sender: who, Known: sm.Saved(sender), Personal: where == "",
		Short: who + where, Detail: who + where + ": " + text, At: time.Now(), Expires: time.Now().Add(6 * time.Hour)}
	go func() {
		if err := notify.Send(context.Background(), setting, ev); err != nil {
			fmt.Fprintln(os.Stderr, "watui:", err)
		}
	}()
}

// headless is the session's view when there is no window: it keeps
// nothing and says errors on the standard error.
type headless struct{}

func (headless) NewMessage(messages.Message)      {}
func (headless) NewScreen([]messages.Message)     {}
func (headless) SetChats([]messages.Chat)         {}
func (headless) PrintError(err error)             { fmt.Fprintln(os.Stderr, "watui:", err) }
func (headless) PrintText(string)                 {}
func (headless) PrintFile(string)                 {}
func (headless) SetStatus(messages.SessionStatus) {}
func (headless) OpenFile(string)                  {}
func (headless) GetWriter() io.Writer             { return io.Discard }
