package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test ROMs, mostly by blargg, that check the emulator against hardware.
// They aren't in the repo; to run them, put the collection in testroms/:
//
//	git clone https://github.com/christopherpow/nes-test-roms testroms
//
// Each ROM reports its result at $6000: $80 while it runs, then 0 if it
// passed or an error code, with a message at $6004.
const testROMDir = "testroms"

// The test ROMs that pass. Ones that don't yet:
//
//   - ppu_vbl_nmi 02, 06, 10, cpu_dummy_writes_ppumem, ppu_read_buffer:
//     PPU timing and open bus details that need a dot by dot PPU
//   - sprdma_and_dmc_dma: when OAM and DMC DMA overlap
//   - dmc_dma_during_read4 (which reports on screen): DMC DMA landing on
//     $2007 and $4016 reads is a cycle off
var passingTestROMs = []string{
	"apu_mixer/dmc.nes",
	"apu_mixer/noise.nes",
	"apu_mixer/square.nes",
	"apu_mixer/triangle.nes",
	"apu_test/rom_singles/1-len_ctr.nes",
	"apu_test/rom_singles/2-len_table.nes",
	"apu_test/rom_singles/3-irq_flag.nes",
	"apu_test/rom_singles/4-jitter.nes",
	"apu_test/rom_singles/5-len_timing.nes",
	"apu_test/rom_singles/6-irq_flag_timing.nes",
	"apu_test/rom_singles/7-dmc_basics.nes",
	"apu_test/rom_singles/8-dmc_rates.nes",
	"cpu_dummy_writes/cpu_dummy_writes_oam.nes",
	"cpu_exec_space/test_cpu_exec_space_apu.nes",
	"cpu_exec_space/test_cpu_exec_space_ppuio.nes",
	"cpu_interrupts_v2/rom_singles/1-cli_latency.nes",
	"cpu_interrupts_v2/rom_singles/2-nmi_and_brk.nes",
	"cpu_interrupts_v2/rom_singles/3-nmi_and_irq.nes",
	"cpu_interrupts_v2/rom_singles/4-irq_and_dma.nes",
	"cpu_interrupts_v2/rom_singles/5-branch_delays_irq.nes",
	"instr_misc/rom_singles/01-abs_x_wrap.nes",
	"instr_misc/rom_singles/02-branch_wrap.nes",
	"instr_misc/rom_singles/03-dummy_reads.nes",
	"instr_misc/rom_singles/04-dummy_reads_apu.nes",
	"instr_test-v5/rom_singles/01-basics.nes",
	"instr_test-v5/rom_singles/02-implied.nes",
	"instr_test-v5/rom_singles/03-immediate.nes",
	"instr_test-v5/rom_singles/04-zero_page.nes",
	"instr_test-v5/rom_singles/05-zp_xy.nes",
	"instr_test-v5/rom_singles/06-absolute.nes",
	"instr_test-v5/rom_singles/07-abs_xy.nes",
	"instr_test-v5/rom_singles/08-ind_x.nes",
	"instr_test-v5/rom_singles/09-ind_y.nes",
	"instr_test-v5/rom_singles/10-branches.nes",
	"instr_test-v5/rom_singles/11-stack.nes",
	"instr_test-v5/rom_singles/12-jmp_jsr.nes",
	"instr_test-v5/rom_singles/13-rts.nes",
	"instr_test-v5/rom_singles/14-rti.nes",
	"instr_test-v5/rom_singles/15-brk.nes",
	"instr_test-v5/rom_singles/16-special.nes",
	"instr_timing/rom_singles/1-instr_timing.nes",
	"instr_timing/rom_singles/2-branch_timing.nes",
	"oam_read/oam_read.nes",
	"ppu_vbl_nmi/rom_singles/01-vbl_basics.nes",
	"ppu_vbl_nmi/rom_singles/03-vbl_clear_time.nes",
	"ppu_vbl_nmi/rom_singles/04-nmi_control.nes",
	"ppu_vbl_nmi/rom_singles/05-nmi_timing.nes",
	"ppu_vbl_nmi/rom_singles/07-nmi_on_timing.nes",
	"ppu_vbl_nmi/rom_singles/08-nmi_off_timing.nes",
	"ppu_vbl_nmi/rom_singles/09-even_odd_frames.nes",
}

func TestROMs(t *testing.T) {
	if _, err := os.Stat(testROMDir); err != nil {
		t.Skip("test ROMs not found in", testROMDir)
	}

	for _, path := range passingTestROMs {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			if result := runTestROM(t, filepath.Join(testROMDir, path)); result != "" {
				t.Error(result)
			}
		})
	}
}

// runTestROM runs a ROM until it reports a result, and returns its message
// if it failed.
func runTestROM(t *testing.T, path string) string {
	rom, err := loadRom(path)
	if err != nil {
		t.Fatal(err)
	}
	console, err := NewConsole(rom)
	if err != nil {
		t.Fatal(err)
	}

	bus := console.Bus
	running := false
	for frame := 0; frame < 60*30; frame++ {
		console.StepFrame()

		// the result is only valid once the ROM writes its signature
		if bus.Read(0x6001) != 0xDE || bus.Read(0x6002) != 0xB0 || bus.Read(0x6003) != 0x61 {
			continue
		}
		status := bus.Read(0x6000)
		if status == 0x80 {
			running = true
			continue
		}
		if !running {
			continue
		}
		if status == 0 {
			return ""
		}

		var text []byte
		for address := uint16(0x6004); address < 0x7000 && bus.Read(address) != 0; address++ {
			text = append(text, bus.Read(address))
		}
		return strings.Join(strings.Fields(string(text)), " ")
	}
	return "timed out"
}
