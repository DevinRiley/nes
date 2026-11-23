package frontend

import (
	"errors"
	"testing"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/netplay"
)

// memorySave keeps a save in memory, counting how often it's stored.
type memorySave struct {
	data   []byte
	stores int
}

func (m *memorySave) Load() ([]byte, error) { return m.data, nil }

func (m *memorySave) Store(data []byte) error {
	m.data = append([]byte{}, data...)
	m.stores++
	return nil
}

func batteryConsole(t *testing.T) *nes.Console {
	console, err := nes.NewConsole(&nes.ROM{PRGData: make([]byte, 0x4000), Battery: true})
	if err != nil {
		t.Fatal(err)
	}
	return console
}

func TestGameLoadsAndStoresItsSave(t *testing.T) {
	saved := make([]byte, 0x2000)
	saved[0] = 0x42
	save := &memorySave{data: saved}
	g := newGame(batteryConsole(t), Options{Save: save}, &audioStream{})
	if g.console.SaveRAM()[0] != 0x42 {
		t.Fatal("the save should be loaded when the game starts")
	}

	// unchanged, it isn't stored again
	for i := 0; i < saveCheckFrames*2; i++ {
		g.saver.frameRan(g)
	}
	if save.stores != 0 {
		t.Fatalf("an unchanged save shouldn't be stored, but was %d times", save.stores)
	}

	// the game saves, and it's stored within a second's frames
	g.console.Bus.Mapper.Write(0x6001, 0x99)
	for i := 0; i < saveCheckFrames; i++ {
		g.saver.frameRan(g)
	}
	if save.stores != 1 || save.data[1] != 0x99 {
		t.Fatal("the changed save should be stored")
	}

	// and when the game ends
	g.console.Bus.Mapper.Write(0x6002, 0x77)
	g.close()
	if save.stores != 2 || save.data[2] != 0x77 {
		t.Error("the save should be stored when the game ends")
	}
}

func TestGamesWithoutBatteriesDontSave(t *testing.T) {
	save := &memorySave{}
	g := newGame(newTestConsole(t), Options{Save: save}, &audioStream{})
	if g.saver != nil {
		t.Error("a cartridge without a battery has no save")
	}
}

func TestNetplayGamesDontSave(t *testing.T) {
	save := &memorySave{data: make([]byte, 0x2000)}
	save.data[0] = 0x42
	g := newGame(batteryConsole(t), Options{Save: save, Netplay: &Netplay{
		Start: func() (netplay.Transport, netplay.Options, error) {
			return nil, netplay.Options{}, errors.New("no other player")
		},
	}}, &audioStream{})
	if g.saver != nil || g.console.SaveRAM()[0] == 0x42 {
		t.Error("netplay games should start without the save, so both players' match")
	}
}
