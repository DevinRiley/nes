//go:build js && wasm

// Command web runs the emulator in a web page, built as WebAssembly. The
// page (index.html) lets the player choose a ROM, and how to play: alone,
// or hosting or joining a netplay game, where the player joining can borrow
// the host's ROM. It passes those to startNES, which this program defines.
// Escape ends the game, and shows the page's picker again.
//
// To build it and try it locally, run go run ./cmd/webserver.
package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"syscall/js"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/internal/frontend"
	"github.com/DevinRiley/nes/netplay"
	"github.com/DevinRiley/nes/netplay/relay"
)

func main() {
	if err := frontend.Run(newPageHome(), 0); err != nil {
		log.Println(err)
	}
}

// choice is what the player chose on the page.
type choice struct {
	name       string
	rom        []byte // nil when joining without one, to borrow the host's
	mode       string // "play", "host", or "join"
	room       string
	inputDelay int // the netplay input delay, when hosting
}

// setUp sets up the game chosen on the page, which, for netplay, connects
// to the relay, and for the player joining without a ROM, waits to borrow
// the host's.
func setUp(c choice) (*frontend.Play, error) {
	ctx := context.Background()
	room := strings.ToUpper(strings.TrimSpace(c.room))
	if c.mode == "join" && room == "" {
		return nil, errors.New("Enter the room code to join")
	}

	// a player joining without a ROM borrows the host's, once the game
	// starts
	var conn *relay.Conn
	if c.rom == nil {
		var err error
		if conn, err = relay.Connect(ctx, relayURL(), relay.Options{Room: room}); err != nil {
			return nil, err
		}
		callPage("showStatus", "Waiting for the host to start the game...")
		if c.rom, err = conn.WaitForStart(ctx, nil); err != nil {
			return nil, err
		}
		c.name = "Room " + room
	}

	rom, err := nes.ParseROM(bytes.NewReader(c.rom))
	if err != nil {
		return nil, err
	}
	console, err := nes.NewConsole(rom)
	if err != nil {
		return nil, err
	}
	g := &frontend.Play{Console: console, Options: frontend.Options{Title: c.name}}
	// games played alone keep their saves in the browser
	if c.mode == "play" && console.HasBattery() {
		if save, err := loadPageSave(console); err != nil {
			log.Println("playing without saving:", err)
		} else {
			g.Options.Save = save
		}
	}

	switch {
	case conn != nil:
		g.Options.Netplay = &frontend.Netplay{
			Start: func() (netplay.Transport, netplay.Options, error) { return conn, sessionOptions(conn), nil },
			Close: func() { conn.Close() },
		}
	case c.mode == "host" || c.mode == "join":
		options := relay.Options{Room: room, Game: console.GameChecksum(), InputDelay: c.inputDelay}
		if conn, err = relay.Connect(ctx, relayURL(), options); err != nil {
			return nil, err
		}
		waiting := "Waiting for the game to start"
		if room == "" {
			waiting = "Room " + conn.Room + "\nWaiting for player 2 to join"
		}
		g.Options.Netplay = &frontend.Netplay{
			Start: func() (netplay.Transport, netplay.Options, error) {
				// lend the ROM, if the other player is borrowing it
				_, err := conn.WaitForStart(ctx, c.rom)
				return conn, sessionOptions(conn), err
			},
			Waiting: waiting,
			Close:   func() { conn.Close() },
		}
	}
	return g, nil
}

// sessionOptions are the netplay options for a game that's started on a
// relay.
func sessionOptions(conn *relay.Conn) netplay.Options {
	return netplay.Options{Player: conn.Player, InputDelay: conn.InputDelay}
}

// relayURL is the relay on the server the page came from.
func relayURL() string {
	location := js.Global().Get("location")
	scheme := "ws://"
	if location.Get("protocol").String() == "https:" {
		scheme = "wss://"
	}
	return scheme + location.Get("host").String() + "/relay"
}

// callPage calls one of the page's functions, if it has it.
func callPage(name string, args ...interface{}) {
	if f := js.Global().Get(name); f.Type() == js.TypeFunction {
		f.Invoke(args...)
	}
}
