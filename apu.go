package nes

import (
	"math"
)

// NTSC CPU clock rate in Hz. The APU runs from the same clock.
const cpuClockRate = 1789773.0

// APU is the NES audio processing unit (2A03). It has five channels: two
// pulse waves, a triangle wave, noise, and a delta modulation channel (DMC)
// that plays samples from memory. A frame counter clocks the envelopes,
// sweeps, and length counters at roughly 240Hz, and can raise an IRQ.
//
// See: https://www.nesdev.org/wiki/APU
type APU struct {
	apuState

	// StartDMA asks the CPU's DMA unit to fetch the sample byte at address
	// for the DMC, which it passes to FillDMC.
	StartDMA func(address uint16)

	// Output receives audio samples at SampleRate. Samples are not generated
	// when Output is nil, or the APU is headless.
	Output     func(sample float32)
	SampleRate float64
	headless   bool

	// Turning the APU's output into samples. This isn't part of apuState,
	// since it doesn't affect the emulation, and restoring it when a state
	// is loaded would only make the audio click.
	sampleCycles float64 // CPU cycles until the next output sample
	mix          float64 // the output on the last APU cycle
	sampleSum    float64
	sampleCount  int
	filters      [3]filter
}

// apuState is everything about the APU that changes as it runs. Like
// cpuState, it can be saved by copying it.
type apuState struct {
	pulse1   pulse
	pulse2   pulse
	triangle triangle
	noise    noise
	dmc      dmc

	oddCycle   bool // pulse timers are clocked every other CPU cycle
	frameCycle uint // CPU cycles into the frame counter sequence
	fiveStep   bool
	irqInhibit bool
	frameIRQ   bool

	frameWrite      byte // the last $4017 write, which takes effect after a delay
	frameWriteDelay byte
}

func NewAPU() *APU {
	apu := &APU{}
	apu.pulse1.onesComplement = true
	apu.noise.shift = 1
	apu.dmc.bitsRemaining = 8
	apu.dmc.silence = true
	apu.dmc.period = dmcTable[0]
	apu.noise.period = noiseTable[0]
	return apu
}

// SetSampleRate sets the rate of the samples sent to Output and sets up the
// filters the NES applies to its audio after mixing.
func (a *APU) SetSampleRate(rate float64) {
	a.SampleRate = rate
	a.sampleCycles = cpuClockRate / rate
	a.filters = [3]filter{
		newHighPassFilter(90, rate),
		newHighPassFilter(440, rate),
		newLowPassFilter(14000, rate),
	}

	// The APU doesn't output 0 when silent: at power on the triangle sits
	// at its highest step. Settle the filters at the current level, as if
	// the APU had been running all along, so the output starts at 0
	// instead of jumping from 0 to that level, which pops.
	level := a.Mix()
	for i := range a.filters {
		level = a.filters[i].settle(level)
	}
}

// IRQ reports whether the APU is holding the CPU's IRQ line.
func (a *APU) IRQ() bool {
	return a.frameIRQ || a.dmc.irq
}

// ReadStatus reads $4015. Reading clears the frame IRQ flag.
func (a *APU) ReadStatus() byte {
	var status byte
	if a.pulse1.length.value > 0 {
		status |= 0x01
	}
	if a.pulse2.length.value > 0 {
		status |= 0x02
	}
	if a.triangle.length.value > 0 {
		status |= 0x04
	}
	if a.noise.length.value > 0 {
		status |= 0x08
	}
	if a.dmc.bytesRemaining > 0 {
		status |= 0x10
	}
	if a.frameIRQ {
		status |= 0x40
	}
	if a.dmc.irq {
		status |= 0x80
	}

	a.frameIRQ = false
	return status
}

// WriteRegister writes one of the APU registers at $4000-$4013, $4015, or
// $4017.
func (a *APU) WriteRegister(address uint16, value byte) {
	switch {
	case address < 0x4004:
		a.pulse1.write(address&0x03, value)
	case address < 0x4008:
		a.pulse2.write(address&0x03, value)
	case address < 0x400C:
		a.triangle.write(address&0x03, value)
	case address < 0x4010:
		a.noise.write(address&0x03, value)
	case address < 0x4014:
		a.dmc.write(address&0x03, value)
	case address == 0x4015:
		a.pulse1.length.setEnabled(value&0x01 != 0)
		a.pulse2.length.setEnabled(value&0x02 != 0)
		a.triangle.length.setEnabled(value&0x04 != 0)
		a.noise.length.setEnabled(value&0x08 != 0)
		a.dmc.irq = false
		if value&0x10 == 0 {
			a.dmc.bytesRemaining = 0
		} else if a.dmc.bytesRemaining == 0 {
			a.dmc.restart()
		}
	case address == 0x4017:
		a.irqInhibit = value&0x40 != 0
		if a.irqInhibit {
			a.frameIRQ = false
		}
		// The new mode takes effect 3 or 4 CPU cycles later, depending on
		// whether the write lands on an APU cycle
		a.frameWrite = value
		if a.oddCycle {
			a.frameWriteDelay = 4
		} else {
			a.frameWriteDelay = 3
		}
	}
}

// Step advances the APU by one CPU cycle.
func (a *APU) Step() {
	a.stepFrameCounter()

	a.oddCycle = !a.oddCycle
	if a.oddCycle {
		a.pulse1.clockTimer()
		a.pulse2.clockTimer()
		a.dmc.clockTimer()
	}
	a.triangle.clockTimer()
	a.noise.clockTimer()
	if a.dmc.needsByte() && a.StartDMA != nil {
		a.dmc.dmaPending = true
		a.StartDMA(a.dmc.address)
	}

	if a.Output != nil && !a.headless {
		a.generateSample()
	}
}

// FillDMC receives a sample byte the DMC asked the CPU's DMA unit for.
func (a *APU) FillDMC(value byte) {
	a.dmc.fill(value)
}

// The frame counter clocks envelopes and the triangle's linear counter on
// every quarter frame, and length counters and sweeps on every half frame.
// In 4-step mode it raises an IRQ at the end of each sequence.
// See: https://www.nesdev.org/wiki/APU_Frame_Counter
func (a *APU) stepFrameCounter() {
	if a.frameWriteDelay > 0 {
		a.frameWriteDelay--
		if a.frameWriteDelay == 0 {
			a.fiveStep = a.frameWrite&0x80 != 0
			a.frameCycle = 0
			// 5-step mode clocks everything immediately
			if a.fiveStep {
				a.quarterFrame()
				a.halfFrame()
			}
			return
		}
	}

	a.frameCycle++

	// In 4-step mode, the IRQ flag is set on each of the last 3 cycles
	if !a.fiveStep && !a.irqInhibit && a.frameCycle >= 29828 && a.frameCycle <= 29830 {
		a.frameIRQ = true
	}

	switch a.frameCycle {
	case 7457, 22371:
		a.quarterFrame()
	case 14913:
		a.quarterFrame()
		a.halfFrame()
	case 29829:
		if !a.fiveStep {
			a.quarterFrame()
			a.halfFrame()
		}
	case 29830:
		if !a.fiveStep {
			a.frameCycle = 0
		}
	case 37281:
		a.quarterFrame()
		a.halfFrame()
	case 37282:
		a.frameCycle = 0
	}
}

func (a *APU) quarterFrame() {
	a.pulse1.envelope.clock()
	a.pulse2.envelope.clock()
	a.noise.envelope.clock()
	a.triangle.clockLinearCounter()
}

func (a *APU) halfFrame() {
	a.pulse1.length.clock()
	a.pulse2.length.clock()
	a.triangle.length.clock()
	a.noise.length.clock()
	a.pulse1.clockSweep()
	a.pulse2.clockSweep()
}

// The channels are mixed with the NES's nonlinear DAC, using lookup tables
// from https://www.nesdev.org/wiki/APU_Mixer
var pulseMixTable, tndMixTable = func() (pulse [31]float64, tnd [203]float64) {
	for i := 1; i < len(pulse); i++ {
		pulse[i] = 95.52 / (8128.0/float64(i) + 100)
	}
	for i := 1; i < len(tnd); i++ {
		tnd[i] = 163.67 / (24329.0/float64(i) + 100)
	}
	return
}()

// Mix returns the APU's current output level, from 0 to about 1.
func (a *APU) Mix() float64 {
	pulseOut := pulseMixTable[a.pulse1.output()+a.pulse2.output()]
	tndOut := tndMixTable[3*int(a.triangle.output())+2*int(a.noise.output())+int(a.dmc.level)]
	return pulseOut + tndOut
}

// generateSample averages the APU's output over each output sample period,
// which also filters out frequencies too high for the output sample rate.
func (a *APU) generateSample() {
	// The mix is only worked out once per APU cycle, which is plenty to
	// average into samples, and saves a lot of time
	if a.oddCycle {
		a.mix = a.Mix()
	}
	a.sampleSum += a.mix
	a.sampleCount++

	a.sampleCycles--
	if a.sampleCycles > 0 {
		return
	}
	a.sampleCycles += cpuClockRate / a.SampleRate

	sample := a.sampleSum / float64(a.sampleCount)
	a.sampleSum = 0
	a.sampleCount = 0

	for i := range a.filters {
		sample = a.filters[i].apply(sample)
	}
	a.Output(float32(sample))
}

// filter is a first-order high-pass or low-pass filter.
type filter struct {
	highPass bool
	alpha    float64
	prevIn   float64
	prevOut  float64
}

func newHighPassFilter(cutoff, sampleRate float64) filter {
	rc := 1 / (2 * math.Pi * cutoff)
	dt := 1 / sampleRate
	return filter{highPass: true, alpha: rc / (rc + dt)}
}

func newLowPassFilter(cutoff, sampleRate float64) filter {
	rc := 1 / (2 * math.Pi * cutoff)
	dt := 1 / sampleRate
	return filter{alpha: dt / (rc + dt)}
}

// settle puts the filter in the state it would reach after a constant input
// of in, and returns its output in that state.
func (f *filter) settle(in float64) float64 {
	f.prevIn = in
	if f.highPass {
		f.prevOut = 0
	} else {
		f.prevOut = in
	}
	return f.prevOut
}

func (f *filter) apply(in float64) float64 {
	var out float64
	if f.highPass {
		out = f.alpha * (f.prevOut + in - f.prevIn)
	} else {
		out = f.prevOut + f.alpha*(in-f.prevOut)
	}
	f.prevIn = in
	f.prevOut = out
	return out
}

// Length counter values, indexed by the 5 bits written to a channel's
// length register.
var lengthTable = [32]byte{
	10, 254, 20, 2, 40, 4, 80, 6, 160, 8, 60, 10, 14, 12, 26, 14,
	12, 16, 24, 18, 48, 20, 96, 22, 192, 24, 72, 26, 16, 28, 32, 30,
}

// lengthCounter silences a channel after a set number of half frames,
// unless halted.
type lengthCounter struct {
	value   byte
	halt    bool
	enabled bool // set through $4015
}

func (l *lengthCounter) load(index byte) {
	if l.enabled {
		l.value = lengthTable[index]
	}
}

func (l *lengthCounter) clock() {
	if !l.halt && l.value > 0 {
		l.value--
	}
}

func (l *lengthCounter) setEnabled(enabled bool) {
	l.enabled = enabled
	if !enabled {
		l.value = 0
	}
}

// envelope produces either a constant volume or a decaying sawtooth volume.
// See: https://www.nesdev.org/wiki/APU_Envelope
type envelope struct {
	start    bool
	loop     bool
	constant bool
	volume   byte // the constant volume, or the decay rate
	divider  byte
	decay    byte
}

func (e *envelope) write(value byte) {
	e.loop = value&0x20 != 0
	e.constant = value&0x10 != 0
	e.volume = value & 0x0F
}

func (e *envelope) clock() {
	if e.start {
		e.start = false
		e.decay = 15
		e.divider = e.volume
		return
	}

	if e.divider > 0 {
		e.divider--
		return
	}

	e.divider = e.volume
	if e.decay > 0 {
		e.decay--
	} else if e.loop {
		e.decay = 15
	}
}

func (e *envelope) output() byte {
	if e.constant {
		return e.volume
	}
	return e.decay
}

var dutyTable = [4][8]byte{
	{0, 1, 0, 0, 0, 0, 0, 0}, // 12.5%
	{0, 1, 1, 0, 0, 0, 0, 0}, // 25%
	{0, 1, 1, 1, 1, 0, 0, 0}, // 50%
	{1, 0, 0, 1, 1, 1, 1, 1}, // 25% negated
}

// pulse is a square wave channel with a variable duty cycle and a sweep
// unit that can bend its pitch.
// See: https://www.nesdev.org/wiki/APU_Pulse
type pulse struct {
	envelope envelope
	length   lengthCounter

	duty   byte
	step   byte
	period uint16
	timer  uint16

	sweepEnabled bool
	sweepNegate  bool
	sweepReload  bool
	sweepPeriod  byte
	sweepShift   byte
	sweepDivider byte
	// pulse 1 negates its sweep with ones' complement, pulse 2 with two's
	onesComplement bool
}

func (p *pulse) write(register uint16, value byte) {
	switch register {
	case 0:
		p.duty = value >> 6
		p.length.halt = value&0x20 != 0
		p.envelope.write(value)
	case 1:
		p.sweepEnabled = value&0x80 != 0
		p.sweepPeriod = (value >> 4) & 0x07
		p.sweepNegate = value&0x08 != 0
		p.sweepShift = value & 0x07
		p.sweepReload = true
	case 2:
		p.period = p.period&0x0700 | uint16(value)
	case 3:
		p.period = p.period&0x00FF | uint16(value&0x07)<<8
		p.length.load(value >> 3)
		p.envelope.start = true
		p.step = 0
	}
}

// clockTimer is called every APU cycle (every other CPU cycle).
func (p *pulse) clockTimer() {
	if p.timer == 0 {
		p.timer = p.period
		p.step = (p.step + 1) & 0x07
	} else {
		p.timer--
	}
}

func (p *pulse) targetPeriod() int {
	change := int(p.period >> p.sweepShift)
	if !p.sweepNegate {
		return int(p.period) + change
	}

	target := int(p.period) - change
	if p.onesComplement {
		target--
	}
	if target < 0 {
		return 0
	}
	return target
}

// The sweep unit mutes the channel when the period is too low, or would
// overflow, even when the sweep is disabled.
func (p *pulse) muted() bool {
	return p.period < 8 || p.targetPeriod() > 0x07FF
}

func (p *pulse) clockSweep() {
	if p.sweepDivider == 0 && p.sweepEnabled && p.sweepShift != 0 && !p.muted() {
		p.period = uint16(p.targetPeriod())
	}

	if p.sweepDivider == 0 || p.sweepReload {
		p.sweepDivider = p.sweepPeriod
		p.sweepReload = false
	} else {
		p.sweepDivider--
	}
}

func (p *pulse) output() byte {
	if p.length.value == 0 || p.muted() || dutyTable[p.duty][p.step] == 0 {
		return 0
	}
	return p.envelope.output()
}

var triangleTable = [32]byte{
	15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
}

// triangle is a triangle wave channel with no volume control. Its linear
// counter is a second, finer grained length counter.
// See: https://www.nesdev.org/wiki/APU_Triangle
type triangle struct {
	length lengthCounter

	control           bool // also halts the length counter
	linearReloadValue byte
	linearCounter     byte
	linearReload      bool

	period uint16
	timer  uint16
	step   byte
}

func (t *triangle) write(register uint16, value byte) {
	switch register {
	case 0:
		t.control = value&0x80 != 0
		t.length.halt = t.control
		t.linearReloadValue = value & 0x7F
	case 2:
		t.period = t.period&0x0700 | uint16(value)
	case 3:
		t.period = t.period&0x00FF | uint16(value&0x07)<<8
		t.length.load(value >> 3)
		t.linearReload = true
	}
}

// clockTimer is called every CPU cycle.
func (t *triangle) clockTimer() {
	if t.timer > 0 {
		t.timer--
		return
	}

	t.timer = t.period
	// Periods below 2 are ultrasonic, and games use them to silence the
	// channel. Hardware would play them, but they just cause popping here.
	if t.length.value > 0 && t.linearCounter > 0 && t.period >= 2 {
		t.step = (t.step + 1) & 0x1F
	}
}

func (t *triangle) clockLinearCounter() {
	if t.linearReload {
		t.linearCounter = t.linearReloadValue
	} else if t.linearCounter > 0 {
		t.linearCounter--
	}

	if !t.control {
		t.linearReload = false
	}
}

func (t *triangle) output() byte {
	// a silenced triangle holds its last level instead of dropping to 0,
	// which would click
	return triangleTable[t.step]
}

// Noise timer periods in CPU cycles
var noiseTable = [16]uint16{4, 8, 16, 32, 64, 96, 128, 160, 202, 254, 380, 508, 762, 1016, 2034, 4068}

// noise produces pseudo-random noise from a linear feedback shift register.
// See: https://www.nesdev.org/wiki/APU_Noise
type noise struct {
	envelope envelope
	length   lengthCounter

	mode   bool // shorter, more metallic sounding sequence
	period uint16
	timer  uint16
	shift  uint16
}

func (n *noise) write(register uint16, value byte) {
	switch register {
	case 0:
		n.length.halt = value&0x20 != 0
		n.envelope.write(value)
	case 2:
		n.mode = value&0x80 != 0
		n.period = noiseTable[value&0x0F]
	case 3:
		n.length.load(value >> 3)
		n.envelope.start = true
	}
}

// clockTimer is called every CPU cycle.
func (n *noise) clockTimer() {
	if n.timer > 0 {
		n.timer--
		return
	}

	n.timer = n.period - 1
	tap := uint16(1)
	if n.mode {
		tap = 6
	}
	feedback := (n.shift ^ (n.shift >> tap)) & 0x01
	n.shift = n.shift>>1 | feedback<<14
}

func (n *noise) output() byte {
	if n.length.value == 0 || n.shift&0x01 != 0 {
		return 0
	}
	return n.envelope.output()
}

// DMC rates in CPU cycles per output bit
var dmcTable = [16]uint16{428, 380, 340, 320, 286, 254, 226, 214, 190, 160, 142, 128, 106, 84, 72, 54}

// dmc plays 1-bit delta encoded samples from CPU memory, or 7-bit PCM
// written directly to $4011.
// See: https://www.nesdev.org/wiki/APU_DMC
type dmc struct {
	irqEnabled bool
	irq        bool
	loop       bool
	period     uint16
	timer      uint16
	level      byte

	sampleAddress  uint16
	sampleLength   uint16
	address        uint16
	bytesRemaining uint16

	buffer        byte
	bufferFull    bool
	dmaPending    bool // waiting for the CPU's DMA unit to fetch a byte
	shift         byte
	bitsRemaining byte
	silence       bool
}

func (d *dmc) write(register uint16, value byte) {
	switch register {
	case 0:
		d.irqEnabled = value&0x80 != 0
		if !d.irqEnabled {
			d.irq = false
		}
		d.loop = value&0x40 != 0
		d.period = dmcTable[value&0x0F]
	case 1:
		d.level = value & 0x7F
	case 2:
		d.sampleAddress = 0xC000 | uint16(value)<<6
	case 3:
		d.sampleLength = uint16(value)<<4 | 1
	}
}

func (d *dmc) restart() {
	d.address = d.sampleAddress
	d.bytesRemaining = d.sampleLength
}

// clockTimer is called every APU cycle (every other CPU cycle), so the
// DMC's output, and its DMA requests, always line up with APU cycles. Each
// time the timer expires, one bit of the sample moves the output level up
// or down by 2.
func (d *dmc) clockTimer() {
	if d.timer > 0 {
		d.timer--
		return
	}
	// the rates are in CPU cycles
	d.timer = d.period/2 - 1

	if !d.silence {
		if d.shift&0x01 != 0 {
			if d.level <= 125 {
				d.level += 2
			}
		} else if d.level >= 2 {
			d.level -= 2
		}
	}
	d.shift >>= 1

	d.bitsRemaining--
	if d.bitsRemaining == 0 {
		d.bitsRemaining = 8
		if d.bufferFull {
			d.silence = false
			d.shift = d.buffer
			d.bufferFull = false
		} else {
			d.silence = true
		}
	}
}

// needsByte reports whether the sample buffer needs the next byte of the
// sample.
func (d *dmc) needsByte() bool {
	return !d.bufferFull && d.bytesRemaining > 0 && !d.dmaPending
}

// fill puts the next byte of the sample, fetched by DMA, in the buffer.
func (d *dmc) fill(value byte) {
	d.dmaPending = false
	if d.bytesRemaining == 0 {
		// the channel was stopped while the byte was being fetched
		return
	}

	d.buffer = value
	d.bufferFull = true
	if d.address == 0xFFFF {
		d.address = 0x8000
	} else {
		d.address++
	}

	d.bytesRemaining--
	if d.bytesRemaining == 0 {
		if d.loop {
			d.restart()
		} else if d.irqEnabled {
			d.irq = true
		}
	}
}
