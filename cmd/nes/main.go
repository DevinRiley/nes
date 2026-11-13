// Command nes runs a NES ROM in a window.
package main

import (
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
// room code, and the other with -join and the code. Pass -server to use a
// relay on another computer.
func main() {
	overscan := flag.Bool("overscan", false, "show all 240 lines, including the top and bottom 8 that TVs hid")
	host := flag.Bool("host", false, "host a netplay game, and print the room code for the other player")
	join := flag.String("join", "", "join a netplay game with its room code")
	server := flag.String("server", "ws://localhost:8080/relay", "the netplay relay server")
	delay := flag.Int("delay", 2, "frames of netplay input delay; both players need the same")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: nes [-overscan] [-host | -join code] <rom.nes>")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	path := flag.Arg(0)

	rom, err := nes.LoadROM(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error loading rom:", err)
		os.Exit(1)
	}

	console, err := nes.NewConsole(rom)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// the state is saved next to the ROM, with the extension .state
	statePath := strings.TrimSuffix(path, filepath.Ext(path)) + ".state"
	options := frontend.Options{
		Title:     filepath.Base(path),
		Overscan:  *overscan,
		SaveState: func() error { return saveStateFile(console, statePath) },
		LoadState: func() error { return loadStateFile(console, statePath) },
	}
	if *host || *join != "" {
		options.Netplay, err = connect(console, *server, strings.ToUpper(*join), *delay)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err := frontend.Run(console, options); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// connect connects to the relay server, creating a room if room is empty,
// or joining it.
func connect(console *nes.Console, server, room string, delay int) (*frontend.Netplay, error) {
	conn, err := relay.Connect(context.Background(), server, room, console.GameChecksum())
	if err != nil {
		return nil, err
	}
	waiting := "Waiting for the game to start"
	if room == "" {
		fmt.Println("room code:", conn.Room)
		waiting = "Room " + conn.Room + "\nWaiting for player 2 to join"
	}
	return &frontend.Netplay{
		Start: func() (netplay.Transport, int, error) {
			return conn, conn.Player, conn.WaitForStart(context.Background())
		},
		Waiting:    waiting,
		InputDelay: delay,
	}, nil
}
