//go:build js && wasm

// Command web runs the emulator in a web page, built as WebAssembly. The
// page (index.html) lets the player choose a ROM, and how to play: alone,
// or hosting or joining a netplay game, where the player joining can borrow
// the host's ROM. It passes those to startNES, which this program defines.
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
	for {
		choice := waitForChoice()
		options, err := setUp(choice)
		if err != nil {
			callPage("showError", err.Error())
			continue
		}

		callPage("hidePicker")
		if err := frontend.Run(options.console, options.Options); err != nil {
			log.Println(err)
		}
		return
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

type game struct {
	frontend.Options
	console *nes.Console
}

func setUp(c choice) (game, error) {
	ctx := context.Background()
	room := strings.ToUpper(strings.TrimSpace(c.room))
	if c.mode == "join" && room == "" {
		return game{}, errors.New("Enter the room code to join")
	}

	// a player joining without a ROM borrows the host's, once the game
	// starts
	var conn *relay.Conn
	if c.rom == nil {
		var err error
		if conn, err = relay.Connect(ctx, relayURL(), relay.Options{Room: room}); err != nil {
			return game{}, err
		}
		callPage("showStatus", "Waiting for the host to start the game...")
		if c.rom, err = conn.WaitForStart(ctx, nil); err != nil {
			return game{}, err
		}
		c.name = "Room " + room
	}

	rom, err := nes.ParseROM(bytes.NewReader(c.rom))
	if err != nil {
		return game{}, err
	}
	console, err := nes.NewConsole(rom)
	if err != nil {
		return game{}, err
	}
	g := game{frontend.Options{Title: c.name, ShowStats: true}, console}

	switch {
	case conn != nil:
		g.Netplay = &frontend.Netplay{
			Start: func() (netplay.Transport, netplay.Options, error) { return conn, sessionOptions(conn), nil },
		}
	case c.mode == "host" || c.mode == "join":
		options := relay.Options{Room: room, Game: console.GameChecksum(), InputDelay: c.inputDelay}
		if conn, err = relay.Connect(ctx, relayURL(), options); err != nil {
			return g, err
		}
		waiting := "Waiting for the game to start"
		if room == "" {
			waiting = "Room " + conn.Room + "\nWaiting for player 2 to join"
		}
		g.Netplay = &frontend.Netplay{
			Start: func() (netplay.Transport, netplay.Options, error) {
				// lend the ROM, if the other player is borrowing it
				_, err := conn.WaitForStart(ctx, c.rom)
				return conn, sessionOptions(conn), err
			},
			Waiting: waiting,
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

// waitForChoice defines startNES(name, rom, mode, room, inputDelay) for
// the page to call with a ROM file's name and contents as a Uint8Array, or
// null to borrow the host's, and how to play, and waits for it.
func waitForChoice() choice {
	choices := make(chan choice, 1)
	start := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		var rom []byte
		if !args[1].IsNull() {
			rom = make([]byte, args[1].Get("length").Int())
			js.CopyBytesToGo(rom, args[1])
		}
		choices <- choice{args[0].String(), rom, args[2].String(), args[3].String(), args[4].Int()}
		return nil
	})
	js.Global().Set("startNES", start)

	c := <-choices
	js.Global().Delete("startNES")
	start.Release()
	return c
}

// callPage calls one of the page's functions, if it has it.
func callPage(name string, args ...interface{}) {
	if f := js.Global().Get(name); f.Type() == js.TypeFunction {
		f.Invoke(args...)
	}
}
