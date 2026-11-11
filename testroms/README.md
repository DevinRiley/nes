# Test ROMs

NES test ROMs that check the emulator against real hardware, run by
`TestROMs` (`testroms_test.go`) and the save state tests. They're copied
from the collection at https://github.com/christopherpow/nes-test-roms,
keeping its directory layout, and only include the ROMs the tests use.

Nearly all of them were written by Shay Green (blargg), and some with or by
Joel Yliluoma (Bisqwit). Each directory's readme explains what its tests
check, how they report results, and who wrote them. The source code for
the tests is in the collection.
