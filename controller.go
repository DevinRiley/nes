package main

// Button bits, in the order the controller reports them
const (
	ButtonA byte = 1 << iota
	ButtonB
	ButtonSelect
	ButtonStart
	ButtonUp
	ButtonDown
	ButtonLeft
	ButtonRight
)

// Controller is a standard NES controller. Writing 1 then 0 to $4016 latches
// the buttons, then each read returns the next button in the order above.
// See: https://www.nesdev.org/wiki/Standard_controller
type Controller struct {
	Buttons byte // buttons currently held, set by the frontend
	strobe  bool
	index   uint8
}

func (c *Controller) Write(value byte) {
	c.strobe = value&0x01 == 1
	if c.strobe {
		c.index = 0
	}
}

func (c *Controller) Read() byte {
	// after all 8 buttons have been read, official controllers return 1
	if c.index > 7 {
		return 1
	}

	value := (c.Buttons >> c.index) & 0x01
	// while strobe is held the controller keeps reporting the A button
	if !c.strobe {
		c.index++
	}
	return value
}
