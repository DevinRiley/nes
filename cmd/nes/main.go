// Command nes runs a NES ROM in a window.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/DevinRiley/nes"
)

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

	if err := runWindow(console, filepath.Base(path), *overscan); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
