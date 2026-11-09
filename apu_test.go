package main

import (
	"math"
	"testing"
)

func stepAPU(a *APU, cycles int) {
	for i := 0; i < cycles; i++ {
		a.Step()
	}
}

func TestAPULengthCounterLoadsWhenEnabled(t *testing.T) {
	a := NewAPU()
	a.WriteRegister(0x4003, 0x08) // length index 1: 254, but pulse 1 is disabled

	if a.ReadStatus()&0x01 != 0 {
		t.Error("disabled channel should not load its length counter")
	}

	a.WriteRegister(0x4015, 0x0F)
	a.WriteRegister(0x4003, 0x08)
	a.WriteRegister(0x4007, 0x08)
	a.WriteRegister(0x400B, 0x08)
	a.WriteRegister(0x400F, 0x08)
	if status := a.ReadStatus(); status&0x0F != 0x0F {
		t.Errorf("expected all four length counters active, got %02X", status)
	}

	a.WriteRegister(0x4015, 0x00)
	if status := a.ReadStatus(); status&0x0F != 0 {
		t.Errorf("disabling channels should clear their length counters, got %02X", status)
	}
}

func TestAPULengthCounterCountsDownOnHalfFrames(t *testing.T) {
	a := NewAPU()
	a.WriteRegister(0x4017, 0x40) // 4-step mode, no IRQ
	a.WriteRegister(0x4015, 0x01)
	a.WriteRegister(0x4003, 0x18) // length index 3: 2 half frames

	stepAPU(a, 3)     // the $4017 write takes effect
	stepAPU(a, 14913) // first half frame
	if a.pulse1.length.value != 1 {
		t.Error("expected 1 after one half frame, got", a.pulse1.length.value)
	}

	stepAPU(a, 29829-14913) // second half frame
	if a.ReadStatus()&0x01 != 0 {
		t.Error("length counter should reach 0 after two half frames")
	}
}

func TestAPULengthCounterHalt(t *testing.T) {
	a := NewAPU()
	a.WriteRegister(0x4015, 0x01)
	a.WriteRegister(0x4000, 0x20) // halt
	a.WriteRegister(0x4003, 0x18)

	stepAPU(a, 29830)
	if a.pulse1.length.value != 2 {
		t.Error("halted length counter should not count down, got", a.pulse1.length.value)
	}
}

func TestAPUFrameIRQ(t *testing.T) {
	a := NewAPU()
	stepAPU(a, 29827)
	if a.IRQ() {
		t.Error("frame IRQ fired early")
	}

	a.Step()
	if !a.IRQ() {
		t.Fatal("frame IRQ should fire at the end of the 4-step sequence")
	}

	if a.ReadStatus()&0x40 == 0 {
		t.Error("status should report the frame IRQ")
	}
	if a.IRQ() {
		t.Error("reading status should clear the frame IRQ")
	}
}

func TestAPUFrameCounterWriteIsDelayed(t *testing.T) {
	for _, test := range []struct {
		oddCycle bool
		delay    int
	}{{false, 3}, {true, 4}} {
		a := NewAPU()
		a.oddCycle = test.oddCycle
		a.WriteRegister(0x4015, 0x01)
		a.WriteRegister(0x4003, 0x18)
		a.WriteRegister(0x4017, 0x80) // 5-step mode clocks a half frame when it takes effect

		stepAPU(a, test.delay-1)
		if a.pulse1.length.value != 2 {
			t.Errorf("odd cycle %v: $4017 write took effect early", test.oddCycle)
		}
		a.Step()
		if a.pulse1.length.value != 1 {
			t.Errorf("odd cycle %v: $4017 write should take effect after %d cycles", test.oddCycle, test.delay)
		}
	}
}

func TestAPUFrameIRQInhibit(t *testing.T) {
	a := NewAPU()
	stepAPU(a, 29830)
	a.WriteRegister(0x4017, 0x40)
	if a.IRQ() {
		t.Error("setting the inhibit flag should clear the frame IRQ")
	}

	stepAPU(a, 29830)
	if a.IRQ() {
		t.Error("frame IRQ should not fire while inhibited")
	}
}

func TestAPUFiveStepModeHasNoIRQ(t *testing.T) {
	a := NewAPU()
	a.WriteRegister(0x4017, 0x80)

	stepAPU(a, 37282*2)
	if a.IRQ() {
		t.Error("5-step mode should not fire a frame IRQ")
	}
}

func TestAPUEnvelopeDecays(t *testing.T) {
	var e envelope
	e.write(0x02) // decay, period 2
	e.start = true

	e.clock()
	if e.output() != 15 {
		t.Fatal("envelope should start at 15, got", e.output())
	}

	// the decay level drops every 3 (period + 1) clocks
	for i := 0; i < 3; i++ {
		e.clock()
	}
	if e.output() != 14 {
		t.Error("expected 14 after 3 clocks, got", e.output())
	}

	for i := 0; i < 14*3; i++ {
		e.clock()
	}
	if e.output() != 0 {
		t.Error("envelope should stop at 0 without loop, got", e.output())
	}
}

func TestAPUEnvelopeLoopsAndConstantVolume(t *testing.T) {
	var e envelope
	e.write(0x20) // loop, period 0
	e.start = true
	for i := 0; i < 17; i++ {
		e.clock()
	}
	if e.output() != 15 {
		t.Error("looping envelope should wrap back to 15, got", e.output())
	}

	e.write(0x1A) // constant volume 10
	if e.output() != 10 {
		t.Error("expected constant volume 10, got", e.output())
	}
}

func TestPulseSweepTargetPeriod(t *testing.T) {
	a := NewAPU()
	for _, p := range []*pulse{&a.pulse1, &a.pulse2} {
		p.period = 0x100
		p.write(1, 0x89) // enabled, negate, shift 1
	}

	if target := a.pulse1.targetPeriod(); target != 0x7F {
		t.Errorf("pulse 1 negates with ones' complement, expected $7F, got %X", target)
	}
	if target := a.pulse2.targetPeriod(); target != 0x80 {
		t.Errorf("pulse 2 negates with two's complement, expected $80, got %X", target)
	}
}

func TestPulseSweepMutes(t *testing.T) {
	var p pulse
	p.period = 7
	if !p.muted() {
		t.Error("periods below 8 should mute the channel")
	}

	p.period = 0x700
	p.write(1, 0x01) // disabled sweep, shift 1: target $A80 overflows
	if !p.muted() {
		t.Error("a target period above $7FF should mute the channel, even with the sweep disabled")
	}
}

func TestPulseSweepChangesPeriod(t *testing.T) {
	var p pulse
	p.period = 0x100
	p.write(1, 0x81) // enabled, period 0, shift 1

	p.clockSweep()
	if p.period != 0x180 {
		t.Errorf("expected period $180 after sweep, got %X", p.period)
	}
}

func TestPulseOutput(t *testing.T) {
	a := NewAPU()
	a.WriteRegister(0x4015, 0x01)
	a.WriteRegister(0x4000, 0xBF) // 50% duty, halt, constant volume 15
	a.WriteRegister(0x4002, 0x10)
	a.WriteRegister(0x4003, 0x08)

	// over one full period the 50% duty cycle should be high half the time
	high := 0
	period := (0x10 + 1) * 2 * 8
	for i := 0; i < period; i++ {
		a.Step()
		if a.pulse1.output() == 15 {
			high++
		}
	}
	if high != period/2 {
		t.Errorf("expected output high for %d of %d cycles, got %d", period/2, period, high)
	}
}

func TestTriangleLinearCounterSilences(t *testing.T) {
	a := NewAPU()
	a.WriteRegister(0x4015, 0x04)
	a.WriteRegister(0x4008, 0x01) // linear counter 1
	a.WriteRegister(0x400A, 0x10)
	a.WriteRegister(0x400B, 0x08)

	stepAPU(a, 7457) // quarter frame reloads the linear counter
	if a.triangle.linearCounter != 1 {
		t.Fatal("linear counter should reload to 1, got", a.triangle.linearCounter)
	}
	step := a.triangle.step
	stepAPU(a, 100)
	if a.triangle.step == step {
		t.Error("triangle should step while its linear counter is above 0")
	}

	stepAPU(a, 14913-7457-100) // next quarter frame counts it down to 0
	step = a.triangle.step
	stepAPU(a, 100)
	if a.triangle.step != step {
		t.Error("triangle should stop when its linear counter reaches 0")
	}
}

func TestNoiseShiftRegister(t *testing.T) {
	n := noise{shift: 1}

	n.clockTimer()
	if n.shift != 0x4000 {
		t.Errorf("expected feedback from bits 0 and 1, got %04X", n.shift)
	}

	n = noise{shift: 0x41, mode: true}
	n.clockTimer()
	if n.shift != 0x20 {
		t.Errorf("mode 1 takes feedback from bits 0 and 6, got %04X", n.shift)
	}
}

func TestDMCPlaysSampleFromMemory(t *testing.T) {
	bus := NewBus(newTestNROM(0x4000))
	a := bus.APU
	a.WriteRegister(0x4010, 0x8F) // IRQ enabled, fastest rate (54 cycles)
	a.WriteRegister(0x4011, 0x40)
	a.WriteRegister(0x4012, 0x00) // sample at $C000
	a.WriteRegister(0x4013, 0x00) // 1 byte
	a.WriteRegister(0x4015, 0x10)
	requests := 0
	a.StartDMA = func(address uint16) {
		requests++
		a.FillDMC(bus.Read(address))
	}

	if a.ReadStatus()&0x10 == 0 {
		t.Error("status should report DMC bytes remaining")
	}

	a.Step()
	if !a.dmc.bufferFull || a.dmc.bytesRemaining != 0 {
		t.Error("DMC should fetch the sample byte when its buffer is empty")
	}
	if requests != 1 {
		t.Error("DMC should fetch its byte with DMA, got requests:", requests)
	}
	if !a.IRQ() {
		t.Error("DMC should raise an IRQ when the sample ends")
	}

	a.WriteRegister(0x4015, 0x00)
	if a.IRQ() {
		t.Error("writing $4015 should clear the DMC IRQ")
	}
}

func TestDMCOutputLevel(t *testing.T) {
	d := dmc{level: 0x40, shift: 0x01, bitsRemaining: 8, period: 2}

	d.clockTimer()
	if d.level != 0x42 {
		t.Errorf("a 1 bit should raise the level by 2, got %02X", d.level)
	}

	d.clockTimer()
	if d.level != 0x40 {
		t.Errorf("a 0 bit should lower the level by 2, got %02X", d.level)
	}
}

func TestAPUMix(t *testing.T) {
	a := NewAPU()
	// a silent triangle still outputs its first step, 15
	a.triangle.step = 16
	if a.Mix() != 0 {
		t.Error("silent APU should output 0, got", a.Mix())
	}

	a.pulse1.length.value = 1
	a.pulse1.period = 0x100
	a.pulse1.envelope.write(0x1F)
	a.pulse1.duty = 3
	if mix := a.Mix(); math.Abs(mix-pulseMixTable[15]) > 1e-9 || mix <= 0 {
		t.Error("expected pulse 1 at full volume in the mix, got", mix)
	}
}

func TestAPUSampleRate(t *testing.T) {
	a := NewAPU()
	samples := 0
	a.Output = func(sample float32) { samples++ }
	a.SetSampleRate(44100)

	stepAPU(a, int(cpuClockRate))
	if samples < 44099 || samples > 44101 {
		t.Error("expected 44100 samples for one second of CPU cycles, got", samples)
	}
}

func TestCPUIRQ(t *testing.T) {
	cpu := newTestCPU()
	cpu.PC = 0x1234
	cpu.Memory.Write(0xFFFE, 0x00)
	cpu.Memory.Write(0xFFFF, 0x90)
	cpu.interrupt()
	cycles := cpu.Cycles // before the test pops the stack

	if cpu.PC != 0x9000 || !cpu.IFlag || cycles != 7 {
		t.Errorf("unexpected state after IRQ: PC:%04X I:%v cycles:%d", cpu.PC, cpu.IFlag, cycles)
	}
	if flags := cpu.stackPop(); flags&0x10 != 0 {
		t.Error("IRQ should push flags with B clear")
	}
	if pc := cpu.stackPop16(); pc != 0x1234 {
		t.Errorf("did not push PC, got %04X", pc)
	}
}

func TestConsoleTakesAPUIRQOnlyWhenEnabled(t *testing.T) {
	// SEI, then CLI, then NOP at $8002
	console := newTestConsole(t, 0x78, 0x58, 0xEA)
	console.Bus.Mapper.(*NROM).PRGROM[0x3FFE] = 0x00 // IRQ vector: $9000
	console.Bus.Mapper.(*NROM).PRGROM[0x3FFF] = 0x90
	console.APU.frameIRQ = true

	console.Step() // SEI
	console.Step() // CLI
	if console.CPU.PC != 0x8002 {
		t.Fatalf("IRQ should wait for the I flag to clear, PC at %04X", console.CPU.PC)
	}

	console.Step()
	if console.CPU.PC != 0x9000 {
		t.Errorf("expected IRQ once the I flag is clear, PC at %04X", console.CPU.PC)
	}
}

func TestAPUStartsWithoutPop(t *testing.T) {
	a := NewAPU()
	peak := 0.0
	a.Output = func(sample float32) { peak = math.Max(peak, math.Abs(float64(sample))) }
	a.SetSampleRate(44100)

	// a silent APU outputs a constant level, which should not come out as
	// a jump from 0 to that level
	stepAPU(a, int(cpuClockRate)/10)
	if peak > 0.001 {
		t.Error("silent APU should start at 0, but peaked at", peak)
	}
}
