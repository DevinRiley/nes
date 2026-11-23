package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

// buildSNES builds the SNES emulator for the browser into dir/snes. It's
// the Rust emulator built into WebAssembly, with a TypeScript shell, so
// its build needs Rust, wasm-bindgen-cli, and Node 18 or later, and is
// run by npm in snes/web.
func buildSNES(dir string) error {
	web := filepath.Join("snes", "web")
	npm := func(args ...string) error {
		cmd := exec.Command("npm", args...)
		cmd.Dir = web
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("building the SNES emulator, which needs Rust, wasm-bindgen-cli, and Node 18 or later (or leave it out with -snes=false): npm %v: %w", args, err)
		}
		return nil
	}
	if _, err := os.Stat(filepath.Join(web, "node_modules")); err != nil {
		if err := npm("ci"); err != nil {
			return err
		}
	}
	if err := npm("run", "build"); err != nil {
		return err
	}
	return copyDir(filepath.Join(web, "dist"), filepath.Join(dir, "snes"))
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
		target := filepath.Join(to, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
