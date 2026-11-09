package main

// The 2A03 has two DMA units that take over the bus from the CPU:
//
//   - OAM DMA copies a page of memory to the PPU's sprite memory when the
//     CPU writes the page number to $4014. It takes 513 or 514 cycles.
//   - DMC DMA fetches the next byte of a sample for the APU's DMC channel.
//     It takes 3 or 4 cycles.
//
// Both halt the CPU, which can only be halted on a read cycle, so they
// start on the CPU's next read. The DMA unit alternates between "get" (read)
// and "put" (write) cycles, so a DMA can need an extra cycle to line up
// with a get cycle. While halted, the CPU keeps repeating the read it was
// halted on, which games can notice when it's a register like $2007.
//
// See: https://www.nesdev.org/wiki/DMA

// StartOAMDMA starts copying page $XX00-$XXFF to OAM.
func (cpu *CPU) StartOAMDMA(page byte) {
	cpu.oamDMA = true
	cpu.oamDMAPage = page
	cpu.needHalt = true
}

// StartDMCDMA starts fetching a sample byte for the DMC, which is passed to
// FillDMC. The DMC needs a dummy cycle after the halt cycle.
func (cpu *CPU) StartDMCDMA(address uint16) {
	cpu.dmcDMA = true
	cpu.dmcAddress = address
	cpu.needHalt = true
	cpu.needDummyRead = true
}

// dma halts the CPU on its read of address and runs the pending DMA.
func (cpu *CPU) dma(address uint16) {
	// the halt cycle repeats the CPU's read
	cpu.startCycle()
	cpu.Memory.Read(address)
	cpu.endCycle()
	cpu.needHalt = false

	// Reading the controllers twice in a row would skip a button, but the
	// controller ports only notice the first of several consecutive reads
	skipDummyReads := address == 0x4016 || address == 0x4017
	dummyRead := func() {
		cpu.startCycle()
		if !skipDummyReads {
			cpu.Memory.Read(address)
		}
		cpu.endCycle()
	}

	var oamCount int
	var value byte

	for cpu.dmcDMA || cpu.oamDMA {
		getCycle := cpu.Cycles%2 == 1
		dmcReady := cpu.dmcDMA && !cpu.needHalt && !cpu.needDummyRead

		// Every cycle counts as the halt or dummy cycle of a DMC DMA that
		// is waiting, even ones that OAM DMA uses
		if cpu.needHalt {
			cpu.needHalt = false
		} else if cpu.needDummyRead {
			cpu.needDummyRead = false
		}

		switch {
		case getCycle && dmcReady:
			cpu.startCycle()
			value := cpu.Memory.Read(cpu.dmcAddress)
			cpu.endCycle()
			cpu.dmcDMA = false
			if cpu.FillDMC != nil {
				cpu.FillDMC(value)
			}
		case getCycle && cpu.oamDMA:
			cpu.startCycle()
			value = cpu.Memory.Read(uint16(cpu.oamDMAPage)<<8 | uint16(oamCount/2))
			cpu.endCycle()
			oamCount++
		case !getCycle && cpu.oamDMA && oamCount%2 == 1:
			cpu.startCycle()
			cpu.Memory.Write(0x2004, value)
			cpu.endCycle()
			oamCount++
			if oamCount == 512 {
				cpu.oamDMA = false
			}
		default:
			// lining up with a get cycle, or the DMC's dummy cycle
			dummyRead()
		}
	}
}
