//go:build !js

package relay

import (
	"net"
	"net/http"
)

// Limits keep anyone from using up a relay that's open to the internet:
// how many rooms there can be at once, and how many connections one client
// can have open. Zero means no limit.
type Limits struct {
	MaxRooms     int
	MaxPerClient int

	// ClientAddress says which client a request is from. By default it's
	// the address it came from, which, behind a proxy like Cloudflare's,
	// is the proxy's, so it should read the header the proxy gives the
	// client's address in instead.
	ClientAddress func(*http.Request) string
}

// NewLimitedHandler returns a relay server with limits.
func NewLimitedHandler(limits Limits) *Handler {
	h := NewHandler()
	h.limits = limits
	if h.limits.ClientAddress == nil {
		h.limits.ClientAddress = remoteHost
	}
	return h
}

// HeaderAddress reads the client's address from a header a proxy sets, like
// Cloudflare's CF-Connecting-IP, which can only be trusted when requests
// can't reach the server any other way.
func HeaderAddress(header string) func(*http.Request) string {
	return func(r *http.Request) string {
		if address := r.Header.Get(header); address != "" {
			return address
		}
		return remoteHost(r)
	}
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// connect counts a client's connection, returning false if they have too
// many already. disconnect stops counting it.
func (h *Handler) connect(client string) bool {
	if h.limits.MaxPerClient == 0 {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[client] >= h.limits.MaxPerClient {
		return false
	}
	h.clients[client]++
	return true
}

func (h *Handler) disconnect(client string) {
	if h.limits.MaxPerClient == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[client]--; h.clients[client] <= 0 {
		delete(h.clients, client)
	}
}
