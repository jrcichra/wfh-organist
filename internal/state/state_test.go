package state

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jrcichra/wfh-organist/internal/types"
)

// drain pulls every message currently queued on the channel
func drain(notesChan chan interface{}) []types.Raw {
	var out []types.Raw
	for {
		select {
		case m := <-notesChan:
			out = append(out, m.(types.Raw))
		default:
			return out
		}
	}
}

func TestCodeToNotesChan(t *testing.T) {
	notesChan := make(chan interface{}, 10)
	s := &State{notesChan: notesChan}

	// a normal stop code is whole 3-byte messages plus the on/off byte
	pressed, err := s.codeToNotesChan("stop/swell/Bourdon 16'", "b0 63 00 b0 62 0b b0 06", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !pressed {
		t.Error("pressed = false, want true")
	}
	msgs := drain(notesChan)
	if len(msgs) != 3 {
		t.Fatalf("got %d messages, want 3", len(msgs))
	}
	want := [][]byte{
		{0xb0, 0x63, 0x00},
		{0xb0, 0x62, 0x0b},
		{0xb0, 0x06, 0x7f}, // the on byte
	}
	for i, m := range msgs {
		if len(m.Data) != 3 {
			t.Errorf("message %d has %d bytes, want 3", i, len(m.Data))
			continue
		}
		for j := range want[i] {
			if m.Data[j] != want[i][j] {
				t.Errorf("message %d = %x, want %x", i, m.Data, want[i])
			}
		}
	}
}

func TestCodeToNotesChanEmptyCode(t *testing.T) {
	// stops without a code (e.g. "Memory B") send nothing instead of panicking
	s := &State{notesChan: make(chan interface{}, 10)}
	if _, err := s.codeToNotesChan("stop/general/Memory B", "", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n := len(s.notesChan); n != 0 {
		t.Errorf("got %d messages, want 0", n)
	}
}

func TestCodeToNotesChanMalformedCode(t *testing.T) {
	// a code that is not a whole number of 3-byte messages is an error,
	// not a panic
	s := &State{notesChan: make(chan interface{}, 10)}
	if _, err := s.codeToNotesChan("stop/x/y", "b0", false); err == nil {
		t.Error("expected an error for a malformed code, got nil")
	}
	if n := len(s.notesChan); n != 0 {
		t.Errorf("got %d messages, want 0", n)
	}
}

func TestStopAndPistonRoundTrip(t *testing.T) {
	dir := t.TempDir()
	yamlData := `stops:
  - Swell:
      - name: "Bourdon 16'"
        code: "b0 63 00 b0 62 0b b0 06"
      - name: "Tremulant"
        code: "b0 63 01 b0 62 30 b0 06"
`
	if err := os.WriteFile(filepath.Join(dir, "stops.yaml"), []byte(yamlData), 0o644); err != nil {
		t.Fatal(err)
	}
	notesChan := make(chan interface{}, 10)
	s := &State{}
	s.Open(dir, notesChan)

	// nothing is pressed on a fresh state
	for _, stop := range s.GetStopsForAPI() {
		if stop.Pressed {
			t.Errorf("%s starts pressed", stop.Name)
		}
	}

	// pressing a stop through the API persists and sends its code
	s.SetStopAPI(APIStop{Name: "Tremulant", Group: "Swell"}, true)
	tremulant, err := s.GetStopAPI(APIStop{Name: "Tremulant", Group: "Swell"})
	if err != nil || !tremulant {
		t.Errorf("GetStopAPI after press = %v, %v; want true", tremulant, err)
	}
	if len(drain(notesChan)) == 0 {
		t.Error("pressing a stop sent no MIDI bytes")
	}

	// a piston remembers its own stop set, separate from the live stops
	s.SetPiston(1, []APIStop{
		{Name: "Bourdon 16'", Group: "Swell", Pressed: true},
		{Name: "Tremulant", Group: "Swell", Pressed: false},
	})
	for _, stop := range s.GetPiston(1) {
		want := stop.Name == "Bourdon 16'"
		if stop.Pressed != want {
			t.Errorf("piston 1 %s pressed = %v, want %v", stop.Name, stop.Pressed, want)
		}
	}
	// storing piston stops must not change the live stop state
	if live, err := s.GetStopAPI(APIStop{Name: "Tremulant", Group: "Swell"}); err != nil || !live {
		t.Errorf("live Tremulant = %v, %v; want true (piston keys must not collide)", live, err)
	}
}
