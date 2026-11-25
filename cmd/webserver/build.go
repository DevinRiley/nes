package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// build writes the site to dir: the page to choose a console on, with the
// NES's page in dir/nes, and the SNES's, if it's wanted, in dir/snes. The
// consoles' pages are the same TypeScript, in web/, around each
// console's emulator, built as WebAssembly: the NES's with Go, and the
// SNES's with Rust.
func build(dir string, snes bool) error {
	consoles := []string{"nes"}
	if snes {
		consoles = append(consoles, "snes")
		if err := buildSNES(); err != nil {
			return fmt.Errorf("building the SNES emulator, which needs Rust and wasm-bindgen-cli (or leave it out with -snes=false): %w", err)
		}
	}
	if err := buildPages(dir, consoles); err != nil {
		return fmt.Errorf("building the pages, which needs Node 18 or later: %w", err)
	}
	return buildNES(filepath.Join(dir, "nes"))
}

// buildNES builds the NES emulator into dir, with Go's JavaScript support
// for running it, which has to come from the same Go version that built it.
func buildNES(dir string) error {
	env := []string{"GOOS=js", "GOARCH=wasm"}
	if err := run(".", env, "go", "build", "-o", filepath.Join(dir, "nes.wasm"), "./cmd/web"); err != nil {
		return fmt.Errorf("building the NES emulator (run this from the repository's root): %w", err)
	}
	wasmExec, err := findWasmExec()
	if err != nil {
		return err
	}
	return copyFile(wasmExec, filepath.Join(dir, "wasm_exec.js"))
}

// buildSNES builds the SNES emulator, and its JavaScript interface, into
// snes/web/pkg, for its page to use.
func buildSNES() error {
	if err := run("snes", nil, "cargo", "build", "--release", "-p", "snes-web", "--target", "wasm32-unknown-unknown"); err != nil {
		return err
	}
	wasm := filepath.Join("target", "wasm32-unknown-unknown", "release", "snes_web.wasm")
	return run("snes", nil, "wasm-bindgen", "--target", "web", "--out-dir", filepath.Join("web", "pkg"), wasm)
}

// buildPages builds the consoles' pages, and copies them to dir.
func buildPages(dir string, consoles []string) error {
	if _, err := os.Stat(filepath.Join("web", "node_modules")); err != nil {
		if err := run("web", nil, "npm", "ci"); err != nil {
			return err
		}
	}
	if err := run("web", nil, "node", append([]string{"build.mjs"}, consoles...)...); err != nil {
		return err
	}
	return copyDir(filepath.Join("web", "dist"), dir)
}

// run runs a command in a directory, with more environment variables,
// showing its output.
func run(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// copyDir copies the files in a directory, and its subdirectories.
func copyDir(from, to string) error {
	return filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		return copyFile(path, filepath.Join(to, rel))
	})
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o644)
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
