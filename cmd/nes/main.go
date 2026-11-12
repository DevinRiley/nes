// Command nes runs a NES ROM in a window.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/internal/frontend"
)

// Keys: arrows, X (A), Z (B), Enter (start), right Shift (select), F5 to
// save the game's state and F9 to load it, F3 to show how fast it's
// running, and Escape to quit.
func main() {
	overscan := flag.Bool("overscan", false, "show all 240 lines, including the top and bottom 8 that TVs hid")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: nes [-overscan] <rom.nes>")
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
	if err := frontend.Run(console, options); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
