package frontend

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/DevinRiley/nes"
)

// Gamepads' buttons, by where they are. A and B are each 2 buttons, so
// either pair next to each other works.
var gamepadBindings = map[ebiten.StandardGamepadButton]byte{
	ebiten.StandardGamepadButtonRightBottom: nes.ButtonB,
	ebiten.StandardGamepadButtonRightLeft:   nes.ButtonB,
	ebiten.StandardGamepadButtonRightRight:  nes.ButtonA,
	ebiten.StandardGamepadButtonRightTop:    nes.ButtonA,
	ebiten.StandardGamepadButtonCenterLeft:  nes.ButtonSelect,
	ebiten.StandardGamepadButtonCenterRight: nes.ButtonStart,
	ebiten.StandardGamepadButtonLeftTop:     nes.ButtonUp,
	ebiten.StandardGamepadButtonLeftBottom:  nes.ButtonDown,
	ebiten.StandardGamepadButtonLeftLeft:    nes.ButtonLeft,
	ebiten.StandardGamepadButtonLeftRight:   nes.ButtonRight,
}

// How far a stick has to be pushed to count as the D-pad
const stickThreshold = 0.5

// gamepadButtons returns the buttons held on the first 2 gamepads whose
// layouts Ebitengine knows, which are controllers 1 and 2.
func gamepadButtons() [2]byte {
	var buttons [2]byte
	player := 0
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		if !ebiten.IsStandardGamepadLayoutAvailable(id) {
			continue
		}
		for button, bit := range gamepadBindings {
			if ebiten.IsStandardGamepadButtonPressed(id, button) {
				buttons[player] |= bit
			}
		}
		buttons[player] |= stickButtons(
			ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickHorizontal),
			ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickVertical))
		if player++; player == len(buttons) {
			break
		}
	}
	return buttons
}

// stickButtons returns the D-pad buttons a stick is pushed towards.
func stickButtons(x, y float64) byte {
	var buttons byte
	if x < -stickThreshold {
		buttons |= nes.ButtonLeft
	}
	if x > stickThreshold {
		buttons |= nes.ButtonRight
	}
	if y < -stickThreshold {
		buttons |= nes.ButtonUp
	}
	if y > stickThreshold {
		buttons |= nes.ButtonDown
	}
	return buttons
}

// gamepadJustPressed is whether any gamepad's button for an NES button was
// just pressed.
func gamepadJustPressed(button byte) bool {
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		for b, bit := range gamepadBindings {
			if bit == button && inpututil.IsStandardGamepadButtonJustPressed(id, b) {
				return true
			}
		}
	}
	return false
}
