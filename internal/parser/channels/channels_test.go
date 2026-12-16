package channels

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jrcichra/wfh-organist/internal/types"
)

func TestReadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "channels.csv")
	// the first line is always treated as a header
	err := os.WriteFile(path, []byte("# input, output, offset\n1,3,-12\n2,0,0\n"), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	records := ReadFile(path)
	if len(records) != 2 {
		t.Fatalf("got %d records, want 2", len(records))
	}
	// channels are stored 0-based; an output of 0 means "drop this channel"
	// and wraps to 255, which the client checks for before sending
	if records[0].InputChannel != 0 || records[0].OutputChannel != 2 || records[0].Offset != -12 {
		t.Errorf("record 0 = %+v, want input 0, output 2, offset -12", records[0])
	}
	if records[1].InputChannel != 1 || records[1].OutputChannel != 255 || records[1].Offset != 0 {
		t.Errorf("record 1 = %+v, want input 1, output 255 (drop sentinel), offset 0", records[1])
	}
}

func TestCheckChannel(t *testing.T) {
	records := []types.MidiCSVRecord{
		{InputChannel: 0, OutputChannel: 0, Offset: 0},
		{InputChannel: 2, OutputChannel: 2, Offset: 0},
		{InputChannel: 14, OutputChannel: 2, Offset: -12}, // channel 15, transposed down an octave
	}
	if got := CheckChannel(14, records); got != 2 {
		t.Errorf("CheckChannel(14) = %d, want 2", got)
	}
	// a channel with no mapping passes through unchanged
	if got := CheckChannel(7, records); got != 7 {
		t.Errorf("CheckChannel(7) = %d, want 7", got)
	}
}

func TestCheckOffset(t *testing.T) {
	records := []types.MidiCSVRecord{
		{InputChannel: 14, OutputChannel: 2, Offset: -12},
		{InputChannel: 3, OutputChannel: 3, Offset: 80},
	}
	if got := CheckOffset(14, 20, records); got != 8 {
		t.Errorf("CheckOffset(14, 20) = %d, want 8", got)
	}
	// a negative offset must not wrap around to a high key (used to give 249)
	if got := CheckOffset(14, 5, records); got != 0 {
		t.Errorf("CheckOffset(14, 5) = %d, want 0", got)
	}
	// an offset must not push a key past the top of the keyboard
	if got := CheckOffset(3, 100, records); got != 127 {
		t.Errorf("CheckOffset(3, 100) = %d, want 127", got)
	}
}
