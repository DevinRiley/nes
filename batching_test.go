package nes

import (
	"math/rand"
	"path/filepath"
	"testing"
)

// The PPU runs behind the CPU, and catches up when something could tell,
// and runs dots faster than Step when it can. This runs a console like
// that side by side with one with the PPU in step every cycle, running
// only with Step, and checks they're never different: the CPU after every
// instruction, which would show any difference in timing straight away,
// and the whole console after every frame.
func TestPPUBehindMatchesLockstep(t *testing.T) {
	paths := append(stateTestROMs(),
		filepath.Join(testROMDir, "ppu_vbl_nmi/rom_singles/05-nmi_timing.nes"),
		filepath.Join(testROMDir, "ppu_vbl_nmi/rom_singles/06-suppression.nes"),
		filepath.Join(testROMDir, "ppu_vbl_nmi/rom_singles/10-even_odd_timing.nes"),
		filepath.Join(testROMDir, "sprite_hit_tests_2005.10.05/09.timing_basics.nes"),
		filepath.Join(testROMDir, "sprite_hit_tests_2005.10.05/11.edge_timing.nes"),
		filepath.Join(testROMDir, "mmc3_test_2/rom_singles/1-clocking.nes"),
		filepath.Join(testROMDir, "mmc3_test_2/rom_singles/3-A12_clocking.nes"),
		filepath.Join(testROMDir, "mmc3_test_2/rom_singles/5-MMC3.nes"),
		filepath.Join(testROMDir, "ppu_read_buffer/test_ppu_read_buffer.nes"))

	for _, path := range paths {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			lockstep := newStateTestConsole(t, path)
			lockstep.lockstep = true
			lockstep.PPU.stepOnly = true
			behind := newStateTestConsole(t, path)

			frames := 600
			if testing.Short() {
				frames = 120
			}
			var lockstepState, behindState State
			for frame := 0; frame < frames; frame++ {
				lockstep.SetButtons(1, stateTestInput(frame))
				lockstep.SetButtons(2, stateTestInput(frame+57))
				behind.SetButtons(1, stateTestInput(frame))
				behind.SetButtons(2, stateTestInput(frame+57))

				// step both an instruction at a time, through a frame
				start := lockstep.PPU.Frame
				for lockstep.PPU.Frame == start {
					lockstep.Step()
					behind.Step()
					if lockstep.CPU.cpuState != behind.CPU.cpuState {
						t.Fatalf("frame %d: the CPUs differ at $%04X (lockstep) and $%04X, cycle %d and %d",
							frame, lockstep.CPU.PC, behind.CPU.PC, lockstep.CPU.Cycles, behind.CPU.Cycles)
					}
				}
				if behind.PPU.Frame != lockstep.PPU.Frame {
					t.Fatalf("frame %d: the PPUs finished the frame on different instructions", frame)
				}

				lockstep.SaveState(&lockstepState)
				behind.SaveState(&behindState)
				if lockstepState != behindState {
					t.Fatalf("frame %d: the consoles' states differ", frame)
				}
				if *lockstep.FrameBuffer() != *behind.FrameBuffer() {
					t.Fatalf("frame %d: the frames differ", frame)
				}
			}
		})
	}
}

// randomPPU returns two PPUs in the same random state: graphics, palette,
// nametables, sprites, and registers, with an MMC3 watching the bus and
// counting scanlines, so the PPU's faster ways of running can be checked
// against Step in situations games might not cover.
func randomPPUs(t *testing.T, random *rand.Rand) [2]*PPU {
	var ppus [2]*PPU
	seed := random.Int63()
	for i := range ppus {
		r := rand.New(rand.NewSource(seed))
		mapper, err := NewMMC3(&ROM{PRGData: make([]byte, 0x8000)})
		if err != nil {
			t.Fatal(err)
		}
		// count scanlines, with the IRQ on
		mapper.Write(0xC000, byte(r.Intn(8)))
		mapper.Write(0xC001, 0)
		mapper.Write(0xE001, 0)
		mapper.Write(0xA000, byte(r.Intn(2)))

		p := NewPPU(mapper)
		for address := uint16(0); address < 0x3F20; address++ {
			p.write(address, byte(r.Intn(256)))
		}
		for i := range p.oam {
			p.oam[i] = byte(r.Intn(256))
		}
		// put sprites in bunches, so lines have more than 8
		for i := 0; i < 64; i++ {
			if r.Intn(2) == 0 {
				p.oam[i*4] = byte(r.Intn(40) + 60)
			}
		}
		p.WriteRegister(0x2000, byte(r.Intn(256))&^ctrlNMIEnable)
		p.WriteRegister(0x2005, byte(r.Intn(256)))
		p.WriteRegister(0x2005, byte(r.Intn(240)))
		p.WriteRegister(0x2001, byte(r.Intn(256))|maskShowBackground)
		p.Scanline = r.Intn(262)
		p.Dot = r.Intn(341)
		p.oddFrame = r.Intn(2) == 0
		ppus[i] = p
	}
	return ppus
}

// busRecorder records every address the PPU puts on its bus, and when,
// passing them on to the mapper.
type busRecorder struct {
	mapper ppuBusWatcher
	log    []busAccess
}

type busAccess struct {
	address uint16
	dot     uint64
}

func (r *busRecorder) PPUBus(address uint16, dot uint64) {
	r.log = append(r.log, busAccess{address, dot})
	r.mapper.PPUBus(address, dot)
}

func TestPPUFastPathsMatchStep(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	rounds := 200
	if testing.Short() {
		rounds = 40
	}
	for round := 0; round < rounds; round++ {
		ppus := randomPPUs(t, random)
		reference, fast := ppus[0], ppus[1]
		reference.stepOnly = true
		mapper := fast.busWatcher
		var recorders [2]*busRecorder
		for i, p := range ppus {
			recorders[i] = &busRecorder{mapper: p.busWatcher}
			p.busWatcher = recorders[i]
		}

		// 3 frames, run in pieces of random sizes, so they stop at all
		// sorts of dots
		end := fast.dots + 3*frameDots
		for fast.dots < end {
			next := fast.dots + uint64(random.Intn(700)+1)
			if next > end {
				next = end
			}
			fast.RunTo(next)
			reference.RunTo(next)
			if fast.ppuState != reference.ppuState {
				t.Fatalf("round %d: the PPUs differ at dot %d (line %d dot %d)", round, next, reference.Scanline, reference.Dot)
			}
			// the mapper has to see the same addresses at the same dots
			fastLog, referenceLog := recorders[1].log, recorders[0].log
			if len(fastLog) != len(referenceLog) {
				t.Fatalf("round %d: the PPUs put %d and %d addresses on the bus by dot %d", round, len(fastLog), len(referenceLog), next)
			}
			for i := range fastLog {
				if fastLog[i] != referenceLog[i] {
					t.Fatalf("round %d: bus access %d differs: $%04X at dot %d, and $%04X at dot %d with Step",
						round, i, fastLog[i].address, fastLog[i].dot, referenceLog[i].address, referenceLog[i].dot)
				}
			}
			recorders[0].log, recorders[1].log = recorders[0].log[:0], recorders[1].log[:0]
		}
		if fast.FrameBuffer != reference.FrameBuffer {
			t.Fatalf("round %d: the frames differ", round)
		}
		fastMapper, referenceMapper := fast.cartridge, reference.cartridge
		var fastState, referenceState mapperState
		mapper.(Mapper).saveState(&fastState)
		recorders[0].mapper.(Mapper).saveState(&referenceState)
		if fastState != referenceState || fastMapper.cartridgeState != referenceMapper.cartridgeState {
			t.Fatalf("round %d: the mappers differ", round)
		}
	}
}
