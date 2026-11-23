// Package relay connects two netplay players through a server, which
// forwards their packets to each other over WebSockets. The server is a
// Handler; players connect with Connect, which works natively and in a
// web browser.
//
// A player connects without a room code to create a room, and gets a code
// to share with the other player, who connects with it. Once both are in,
// the server starts the game, then forwards the binary messages each sends
// to the other. Before that, the server sends text messages, as JSON
// encoded messages.
//
// Like two people playing one console, the player who joins doesn't need
// their own copy of the game: if they join without one, the host lends
// them theirs, which is sent in chunks before the game starts.
package relay

// message is what the server sends players before their packets.
type message struct {
	Room   string `json:"room,omitempty"`
	Player int    `json:"player"`
	Start  bool   `json:"start,omitempty"`
	Lend   bool   `json:"lend,omitempty"` // the host has to lend their ROM
	Error  string `json:"error,omitempty"`

	// InputDelay is the host's choice of netplay input delay, which both
	// players have to use
	InputDelay int `json:"inputDelay"`
}

// The most frames of input delay a host can choose
const maxInputDelay = 8

// A lent ROM is sent in binary messages of up to romChunkSize bytes, each
// with a header: 'R', then the ROM's size, the chunk's offset, and a CRC-32
// of the whole ROM, all 4 bytes, little endian.
const (
	romChunkSize   = 32 * 1024
	romChunkHeader = 13
	maxROMSize     = 8 * 1024 * 1024
)

// The console a room is for, if a player doesn't say
const defaultConsole = "nes"
