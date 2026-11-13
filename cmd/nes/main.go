// Command nes runs a NES ROM in a window.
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

// Keys: arrows, X (A), Z (B), Enter (start), right Shift (select), F5 to
// save the game's state and F9 to load it, F3 to show how fast it's
// running, and Escape to quit.
//
// To play someone over the network, run go run ./cmd/webserver, which
// runs the relay server, then one player runs with -host, which prints a
// room code, and the other with -join and the code. The player joining
// doesn't need the ROM: without one, they borrow the host's. Pass -server
// to use a relay on another computer.
func main() {
	overscan := flag.Bool("overscan", false, "show all 240 lines, including the top and bottom 8 that TVs hid")
	host := flag.Bool("host", false, "host a netplay game, and print the room code for the other player")
	join := flag.String("join", "", "join a netplay game with its room code; without a ROM, borrow the host's")
	server := flag.String("server", "ws://localhost:8080/relay", "the netplay relay server")
	delay := flag.Int("delay", 2, "frames of netplay input delay; both players need the same")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: nes [-overscan] [-host] <rom.nes>")
		fmt.Fprintln(os.Stderr, "       nes [-overscan] -join code [rom.nes]")
		flag.PrintDefaults()
	}
	flag.Parse()
	room := strings.ToUpper(*join)
	borrowing := room != "" && flag.NArg() == 0
	if flag.NArg() > 1 || (flag.NArg() == 0 && !borrowing) {
		flag.Usage()
		os.Exit(2)
	}
	ctx := context.Background()

	var data []byte
	var title string
	var conn *relay.Conn
	var err error
	if borrowing {
		conn, err = relay.Connect(ctx, *server, room, 0)
		check(err)
		fmt.Println("waiting for the game to start, to borrow the host's ROM")
		data, err = conn.WaitForStart(ctx, nil)
		check(err)
		title = "Room " + room
	} else {
		data, err = os.ReadFile(flag.Arg(0))
		check(err)
		title = filepath.Base(flag.Arg(0))
	}

	rom, err := nes.ParseROM(bytes.NewReader(data))
	check(err)
	console, err := nes.NewConsole(rom)
	check(err)
	options := frontend.Options{Title: title, Overscan: *overscan}

	switch {
	case borrowing:
		options.Netplay = &frontend.Netplay{
			Start:      func() (netplay.Transport, int, error) { return conn, conn.Player, nil },
			InputDelay: *delay,
		}
	case *host || room != "":
		conn, err = relay.Connect(ctx, *server, room, console.GameChecksum())
		check(err)
		waiting := "Waiting for the game to start"
		if room == "" {
			fmt.Println("room code:", conn.Room)
			waiting = "Room " + conn.Room + "\nWaiting for player 2 to join"
		}
		options.Netplay = &frontend.Netplay{
			Start: func() (netplay.Transport, int, error) {
				// lend the ROM, if the other player is borrowing it
				_, err := conn.WaitForStart(ctx, data)
				return conn, conn.Player, err
			},
			Waiting:    waiting,
			InputDelay: *delay,
		}
	default:
		// the state is saved next to the ROM, with the extension .state
		path := flag.Arg(0)
		statePath := strings.TrimSuffix(path, filepath.Ext(path)) + ".state"
		options.SaveState = func() error { return saveStateFile(console, statePath) }
		options.LoadState = func() error { return loadStateFile(console, statePath) }
	}

	check(frontend.Run(console, options))
}

// check exits with the error, if there is one.
func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
