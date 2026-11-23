// Command webserver builds the emulators for the web and serves them, the
// NES's at / and the SNES's at /snes/, along with the netplay relay at
// /relay, to try them in a browser. Run it from the repository's root:
//
//	go run ./cmd/webserver
//
// then open http://localhost:8080. With -out, it writes the site to a
// directory instead, to host somewhere else.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/DevinRiley/nes/netplay/relay"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to serve on")
	out := flag.String("out", "", "write the site to this directory instead of serving it")
	snes := flag.Bool("snes", true, "build the SNES emulator too, at /snes/, which needs Rust and Node")
	flag.Parse()

	dir := *out
	if dir == "" {
		var err error
		if dir, err = os.MkdirTemp("", "nes-web"); err != nil {
			log.Fatal(err)
		}
		defer os.RemoveAll(dir)
	}

	if err := buildNES(dir); err != nil {
		log.Fatal(err)
	}
	if *snes {
		if err := buildSNES(dir); err != nil {
			log.Fatal(err)
		}
	}
	if *out != "" {
		return
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(dir)))
	mux.Handle("/relay", relay.NewHandler())
	fmt.Printf("serving the emulator at http://%s, and the netplay relay at ws://%s/relay\n", *addr, *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// buildNES writes the NES emulator's site to dir: the page and its images,
// the emulator built as WebAssembly, and Go's JavaScript support for
// running it, which has to come from the same Go version that built it.
func buildNES(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	cmd := exec.Command("go", "build", "-o", filepath.Join(dir, "nes.wasm"), "./cmd/web")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("building the emulator (run this from the repository's root): %w", err)
	}

	wasmExec, err := findWasmExec()
	if err != nil {
		return err
	}
	files := map[string]string{
		"index.html":   filepath.Join("cmd", "web", "index.html"),
		"saves.js":     filepath.Join("cmd", "web", "saves.js"),
		"wasm_exec.js": wasmExec,
	}
	images, err := filepath.Glob(filepath.Join("cmd", "web", "images", "*.png"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		return err
	}
	for _, image := range images {
		files[filepath.Join("images", filepath.Base(image))] = image
	}
	for name, source := range files {
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// findWasmExec finds wasm_exec.js in the Go installation, which moved from
// misc/wasm to lib/wasm in Go 1.24.
func findWasmExec() (string, error) {
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		goroot = []byte(runtime.GOROOT())
	}
	for _, dir := range []string{"lib", "misc"} {
		path := filepath.Join(strings.TrimSpace(string(goroot)), dir, "wasm", "wasm_exec.js")
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("can't find wasm_exec.js in the Go installation at %s", goroot)
}
