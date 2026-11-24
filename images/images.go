// Package images has the pictures the players and the web pages share.
package images

import _ "embed"

// Logo is the logo, as a PNG, at 3 times its pixel art's size.
//
//go:embed super-relax-turbo-logo-hd-3x.png
var Logo []byte
