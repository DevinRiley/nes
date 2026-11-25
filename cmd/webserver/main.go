// Command webserver builds the emulators for the web and serves them, with
// the page to choose one at /, the NES's at /nes/, and the SNES's at /snes/,
// along with the netplay relay at /relay, to try them in a browser. Run it from the repository's root:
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

	"github.com/DevinRiley/nes/netplay/relay"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to serve on")
	out := flag.String("out", "", "write the site to this directory instead of serving it")
	snes := flag.Bool("snes", true, "build the SNES emulator too, at /snes/, which needs Rust")
	flag.Parse()

	dir := *out
	if dir == "" {
		var err error
		if dir, err = os.MkdirTemp("", "nes-web"); err != nil {
			log.Fatal(err)
		}
		defer os.RemoveAll(dir)
	}

	if err := build(dir, *snes); err != nil {
		log.Fatal(err)
	}
	if *out != "" {
		return
	}

	mux := http.NewServeMux()
	mux.Handle("/", uncached(http.FileServer(http.Dir(dir))))
	mux.Handle("/relay", relay.NewHandler())
	fmt.Printf("serving the emulator at http://%s, and the netplay relay at ws://%s/relay\n", *addr, *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// uncached has browsers check for newer files each time, as they can guess
// otherwise, and keep showing old ones.
func uncached(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		handler.ServeHTTP(w, r)
	})
}
