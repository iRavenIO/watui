# watui

WhatsApp in the terminal. watui started as a fork of
[whatscli](https://github.com/normen/whatscli) and was called whatscli until
October 2026; on its first start it moves the old `whatscli` config and data
folders to `watui`, so the login and chats carry over.

> This fork has a new interface, laid out like WhatsApp Web and driven like
> Vim: a chat list with pictures, last messages and unread badges, message
> bubbles with day separators and read ticks, replies, search, and Persian /
> Arabic text shaped and in reading order. Profile pictures are real images
> in terminals with Sixel (foot). Unread counts are kept between runs.
>
> Keys: `j`/`k` move, `Enter` opens a chat, `h`/`l`/`Tab` switch panes,
> `i` types a message (`Esc` back), `/` searches, `n`/`N` next match, `u`
> unread chats only, `r` reply, `y` copy, `o`/`d`/`s` open, download, show,
> `gx` open link, `K` info, `xx` delete for everyone, `S` sort the chat
> list (recent, unread first, name), `:` commands, `:q` quits, `?` help.
>
> Chats, unread counts and recent messages are saved in
> `~/.local/share/watui/store.json`, so they survive a restart. WhatsApp
> sends older history only right after linking: `:reset` and scan the QR
> code to get it, `:sync` fills in older messages of chats that have some.
> A person seen under WhatsApp's hidden id (@lid) is merged into their
> phone-number chat.
> Upstream: https://github.com/normen/whatscli


A command line interface for WhatsApp, based on [go-whatsmeow](https://github.com/tulir/whatsmeow) and [tview](https://github.com/rivo/tview)

![watui screenshot](/doc/screenshot.png?raw=true "watui")

## Features

Things that work.

- Sending and receiving WhatsApp messages in a command line app
- Connects through the Web App API without a browser
- Uses QR code for simple setup
- Allows downloading and opening image/video/audio/document attachments
- Allows sending images, video, audio and documents
- Allows color customization
- Allows basic group management
- Supports desktop notifications
- Binaries for Windows, Mac, Linux and RaspBerry Pi

### Caveats

Heres some things you might expect to work that don't. Plus some other things I should mention.

- Message history depends on what WhatsApp syncs to companion devices and may require `/backlog`
- No automation of messages, no sending of messages through shell commands
- Meta obviously doesn't endorse or like these kinds of apps and they're likely to break when WhatsApp changes stuff in their web app

## Similar Apps

Similar but more features:
- [Nchat](https://github.com/d99kris/nchat)

## Installation

How to get it running and how to use it

### Single binary (macOS and Linux)

Build one self-contained binary per platform, no C compiler and nothing else
to install (`CGO_ENABLED=0`):

- `make dist` writes `dist/watui-{darwin,linux}-{arm64,amd64}`
- macOS: pick `darwin-arm64` (Apple silicon) or `darwin-amd64` (Intel), then
  `chmod +x watui-darwin-arm64 && xattr -d com.apple.quarantine watui-darwin-arm64`
  (the binary is not signed), and move it into your PATH as `watui`
- Linux: pick `linux-arm64` or `linux-amd64`, `chmod +x`, and move it into your PATH as `watui`

Platform notes: macOS uses `pbcopy`/`pbpaste`, `open` and `osascript` (all built
in). Linux uses `wl-copy`/`wl-paste` on Wayland or `xclip`/`xsel` on X11 for the
clipboard, `xdg-open` for files, and desktop notifications through D-Bus. When
one of these is missing the app says so instead of failing. Images in the chat
list need a Sixel terminal (iTerm2 or WezTerm on macOS, foot and others on
Linux); `WATUI_SIXEL=1` forces it on, `0` off. Config and data live under
`~/Library/Application Support` on macOS and `~/.config` / `~/.local/share` on
Linux. The `show_command` for image previews defaults to `jp2a`, which you
install separately if you want it.

### Upstream whatscli releases

The original whatscli (without this fork's changes) is released here:

- Download a release
- Put the binary in your PATH (optional)
- Run with `whatscli`
- Scan the QR code with WhatsApp on your phone (resize shell or change font size to see whole code)

### Package Managers (upstream whatscli)

Some ways to install via package managers are supported but the installed version might be out of date.

#### MacOS (homebrew)

- `brew install normen/tap/whatscli`

#### Arch Linux (AUR)

- `https://aur.archlinux.org/packages/whatscli/`

## Usage

Most information, all commands and key bindings are availabe through the in-app help, simply type `/help` and/or `/commands`.

### Login

When starting up, watui will immediately try to connect to the WhatsApp server to log in. Keep your phone ready to scan the appearing QR code in WhatsApp on your Phone. If you don't manage to scan the code quick enough just restart the application. If you can not see the whole QR code, reduce the font size of your terminal or increase the window size.

After scanning the QR code the chats should be populated. After you have done this once, watui will be able to log into WhatsApp automatically on start. To log out of WhapsApp completely type `/logout`.

### Messaging / Commands

Select a chat on the left and start typing in the input field at the bottom to send messages. Switch between the chat list and the input fiel with `<Tab>`.

For issuing commands the same input field is used. By default commands are prefixed with `/`. You can for example use the `/sendimage /path/to/file.jpg` command to send images, see `/help` for more commands.

When paths are given for commands you don't need to surround the path in quotes, even if it contains spaces. Also don't prefix spaces with backslashes (as the copy-paste function of MacOS does for example).

### Messages

When pressing `Ctrl-w` (default mapping) you enter "message selection mode" which allows selecting a single message and performing operations on them. For example pressing `o` while a message is selected allows opening any attachments through an external application.

#### Image display

You can display images in watui using external programs that convert the image to UTF characters. I found that `jp2a` works well for jpeg images, it is available through package managers on most systems. However the "image quality" leaves a lot to be desired. The [PIXterm](https://github.com/eliukblau/pixterm) app allows displaying true-color versions of the images which are quite recognizable already.

To configure the used command and its parameters edit the `show_command` parameter in `watui.config`, see `/help` for the config file location.

#### Copy-Pasting User IDs

Some commands such as the `/add` and `/remove` require a "user id" as their input. You can copy the user ID of a selected chat or a selected message to the clipboard with `Ctrl-c` (default mapping) and easily append them to the current input using `Ctrl-v`.

### Notifications

The app supports basic desktop notifications through the `gen2brain/beeep` library, to enable it set `enable_notifications = true` in `watui.config`. Set `use_terminal_bell = true` to ring your terminal's bell instead of sending a desktop notification.

### Configuration

Most key bindings, colors and other options can be configured in the `watui.config` file, the `/help` command shows its location.

## Development

This app started as my first attempt at writing something in go. Some areas that are marked with `TODO` can still be improved but work mostly. If you want to contribute features or improve the code thats great, send a PR and we can discuss.

### Building

Using a recent version of go, building should be straightforward. Either use `go build`, `go run` etc. or use the included Makefile.

### Structure Overview

The `main.go` contains most UI elements which are based around a tview app running on the main routine. It uses a keymap configuration based on the tslocum/cbind library. Apart from that it mostly manages the selection of messages in the current chat as well as displaying the messages and chat list that the session manager sends.

The `messages/session_manager.go` runs a separate go routine to receive messages from the `go-whatsmeow` library which in turn runs the websocket connection to the WhatsApp server. The session manager receives the messages from `go-whatsmeow` and the commands from the UI via channels that it drains on its main routine. It then updates the UI accordingly using the `UiMessageHandler` interface. This ensures "thread safe" management of the connection and data while both UI and network connection run separately.

Session manager is designed "object like", the MessageDatabase in `messages/storage.go` is similar and somewhat linked to the session manager. In theory the session manager could be run multiple times (multiple accounts) or a different implementation of a session manager could connect to a different service like e.g. Telegram.

In `messages/messages.go` most interfaces and data structures for communication are kept.

The `config/settings.go` keeps a singleton `Config` struct with the config that is loaded via the gopkg.in/ini.v1 library when the app starts. This makes it easy to quickly add new configuration items with default values that can be used across the app.

## License

This software is released under MIT license. Remember that this gives you all freedom except for slapping your name on it.
