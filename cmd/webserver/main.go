// Command webserver builds the emulators for the web and serves them, with
// the page to choose one at /, the NES's at /nes/, and the SNES's at /snes/,
// along with the netplay relay at /relay, to try them in a browser. Run it from the repository's root:
//
//	go run ./cmd/webserver
//
// then open http://localhost:8080. With -out, it writes the site to a
// directory instead, to host somewhere else, and with -site, it serves a
// site that was written that way, without building it, as the Dockerfile
// does, with limits on the relay for a server open to the internet.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"time"

	"github.com/DevinRiley/nes/netplay/relay"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to serve on")
	out := flag.String("out", "", "write the site to this directory instead of serving it")
	site := flag.String("site", "", "serve the site in this directory, written by -out, instead of building it")
	snes := flag.Bool("snes", true, "build the SNES emulator too, at /snes/, which needs Rust")
	maxRooms := flag.Int("max-rooms", 0, "the most netplay games at once (0 for no limit)")
	maxPerClient := flag.Int("max-per-client", 0, "the most netplay connections from one address at once (0 for no limit)")
	clientHeader := flag.String("client-ip-header", "", "the header a proxy in front of the server gives clients' addresses in, like CF-Connecting-IP, which is only safe to trust if the proxy is the only way in")
	flag.Parse()

	dir := *site
	if dir == "" {
		dir = *out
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
	}

	limits := relay.Limits{MaxRooms: *maxRooms, MaxPerClient: *maxPerClient}
	if *clientHeader != "" {
		limits.ClientAddress = relay.HeaderAddress(*clientHeader)
	}
	mux := http.NewServeMux()
	mux.Handle("/", headers(http.FileServer(noListings{http.Dir(dir)})))
	mux.Handle("/relay", relay.NewLimitedHandler(limits))
	server := &http.Server{
		Addr:    *addr,
		Handler: mux,
		// so slow clients can't hold connections open; the relay's are WebSockets, which aren't held to WriteTimeout
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	fmt.Printf("serving the emulator at http://%s, and the netplay relay at ws://%s/relay\n", *addr, *addr)
	log.Fatal(server.ListenAndServe())
}

// headers has browsers check for newer files each time, as they can guess
// otherwise, and keep showing old ones, and not guess files' types.
func headers(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		handler.ServeHTTP(w, r)
	})
}

// noListings serves a directory's index.html, but not a list of its files
// when it doesn't have one.
type noListings struct {
	http.FileSystem
}

func (n noListings) Open(name string) (http.File, error) {
	file, err := n.FileSystem.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err == nil && info.IsDir() {
		index, err := n.FileSystem.Open(path.Join(name, "index.html"))
		if err != nil {
			file.Close()
			return nil, errors.Join(fs.ErrNotExist, err)
		}
		index.Close()
	}
	return file, nil
}
