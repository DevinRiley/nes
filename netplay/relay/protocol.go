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
package relay

// message is what the server sends players before their packets.
type message struct {
	Room   string `json:"room,omitempty"`
	Player int    `json:"player"`
	Start  bool   `json:"start,omitempty"`
	Error  string `json:"error,omitempty"`
}
