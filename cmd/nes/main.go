// Command nes plays NES games in a window.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/internal/frontend"
	"github.com/DevinRiley/nes/netplay"
	"github.com/DevinRiley/nes/netplay/relay"
)

// Without a ROM, it shows the ROMs in the roms directory to choose from.
// Gamepads work, the second as controller 2, or the keyboard as controller
// 1: arrows, X (A), Z (B), Enter (start), right Shift (select). F5 to
// save the game's state and F9 to load it, F3 to show how fast it's
// running, and Escape to go back to the ROMs, or on them, to quit.
//
// To play someone over the network, run go run ./cmd/webserver, which
// runs the relay server, then one player runs with -host, which prints a
// room code, and the other with -join and the code. The player joining
// doesn't need the ROM: without one, they borrow the host's. Pass -server
// to use a relay on another computer.
func main() {
	overscan := flag.Bool("overscan", false, "show all 240 lines, including the top and bottom 8 that TVs hid")
	scale := flag.Int("scale", 3, "how many times bigger than the NES's picture to make the window; it can be resized too")
	roms := flag.String("roms", "roms", "the directory of ROMs to choose from")
	host := flag.Bool("host", false, "host a netplay game, and print the room code for the other player")
	join := flag.String("join", "", "join a netplay game with its room code; without a ROM, borrow the host's")
	server := flag.String("server", "ws://localhost:8080/relay", "the netplay relay server")
	delay := flag.Int("delay", 3, "frames of netplay input delay, when hosting; the player joining uses the host's")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: nes [-overscan] [-scale n] [-roms dir] [rom.nes]")
		fmt.Fprintln(os.Stderr, "       nes [-overscan] [-scale n] -host rom.nes")
		fmt.Fprintln(os.Stderr, "       nes [-overscan] [-scale n] -join code [rom.nes]")
		flag.PrintDefaults()
	}
	flag.Parse()
	room := strings.ToUpper(*join)
	borrowing := room != "" && flag.NArg() == 0
	if flag.NArg() > 1 || (*host && flag.NArg() == 0) {
		flag.Usage()
		os.Exit(2)
	}

	open := func(path string) (*frontend.Play, error) {
		return openROM(path, *overscan)
	}
	menu := frontend.NewMenu(*roms, open)

	switch {
	case borrowing || *host || room != "":
		play, err := netplayGame(flag.Arg(0), room, *server, *delay, *overscan)
		check(err)
		menu.PlayNext(play)
	case flag.NArg() == 1:
		play, err := open(flag.Arg(0))
		check(err)
		menu.PlayNext(play)
	}
	check(frontend.Run(menu, *scale))
}

// openROM starts playing a ROM. Its save, for games with a battery, is
// kept next to it, with the extension .sav, and its save state, from F5,
// with the extension .state.
func openROM(path string, overscan bool) (*frontend.Play, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	console, err := newConsole(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	statePath := strings.TrimSuffix(path, filepath.Ext(path)) + ".state"
	return &frontend.Play{Console: console, Options: frontend.Options{
		Title:     filepath.Base(path),
		Overscan:  overscan,
		SaveState: func() error { return saveStateFile(console, statePath) },
		LoadState: func() error { return loadStateFile(console, statePath) },
		Save:      saveFileFor(path),
	}}, nil
}

// netplayGame hosts or joins a netplay game on a relay: hosting creates a
// room, and joining one with an empty path borrows the host's ROM.
func netplayGame(path, room, server string, delay int, overscan bool) (*frontend.Play, error) {
	ctx := context.Background()
	options := frontend.Options{Overscan: overscan}

	if path == "" {
		conn, err := relay.Connect(ctx, server, relay.Options{Room: room})
		if err != nil {
			return nil, err
		}
		fmt.Println("waiting for the game to start, to borrow the host's ROM")
		data, err := conn.WaitForStart(ctx, nil)
		if err != nil {
			return nil, err
		}
		console, err := newConsole(data)
		if err != nil {
			return nil, err
		}
		options.Title = "Room " + room
		options.Netplay = &frontend.Netplay{
			Start: func() (netplay.Transport, netplay.Options, error) { return conn, sessionOptions(conn), nil },
			Close: func() { conn.Close() },
		}
		return &frontend.Play{Console: console, Options: options}, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	console, err := newConsole(data)
	if err != nil {
		return nil, err
	}
	conn, err := relay.Connect(ctx, server, relay.Options{Room: room, Game: console.GameChecksum(), InputDelay: delay})
	if err != nil {
		return nil, err
	}
	waiting := "Waiting for the game to start"
	if room == "" {
		fmt.Println("room code:", conn.Room)
		waiting = "Room " + conn.Room + "\nWaiting for player 2 to join"
	}
	options.Title = filepath.Base(path)
	options.Netplay = &frontend.Netplay{
		Start: func() (netplay.Transport, netplay.Options, error) {
			// lend the ROM, if the other player is borrowing it
			_, err := conn.WaitForStart(ctx, data)
			return conn, sessionOptions(conn), err
		},
		Waiting: waiting,
		Close:   func() { conn.Close() },
	}
	return &frontend.Play{Console: console, Options: options}, nil
}

func newConsole(data []byte) (*nes.Console, error) {
	rom, err := nes.ParseROM(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return nes.NewConsole(rom)
}

// sessionOptions are the netplay options for a game that's started on a
// relay.
func sessionOptions(conn *relay.Conn) netplay.Options {
	return netplay.Options{Player: conn.Player, InputDelay: conn.InputDelay}
}

// check exits with the error, if there is one.
func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
