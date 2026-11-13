// Package netgame plays a NES console with netplay. Player 1's input goes
// to controller 1, and player 2's to controller 2.
package netgame

import (
	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/netplay"
)

// Game adapts a console to netplay.Game.
type Game struct {
	console *nes.Console
	states  [netplay.StateSlots]nes.State
}

func New(console *nes.Console) *Game {
	return &Game{console: console}
}

func (g *Game) RunFrame(inputs [2]byte, headless bool) {
	g.console.SetButtons(1, inputs[0])
	g.console.SetButtons(2, inputs[1])
	g.console.SetHeadless(headless)
	g.console.StepFrame()
	g.console.SetHeadless(false)
}

func (g *Game) SaveState(slot int) {
	g.console.SaveState(&g.states[slot])
}

func (g *Game) LoadState(slot int) {
	// the states are all saved from this console, so they always load
	g.console.LoadState(&g.states[slot])
}

func (g *Game) Checksum(slot int) uint32 {
	return g.states[slot].Checksum()
}
