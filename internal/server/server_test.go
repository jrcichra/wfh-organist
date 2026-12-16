package server

import (
	"testing"

	"github.com/jrcichra/wfh-organist/internal/types"
)

func TestChannelOf(t *testing.T) {
	tests := []struct {
		name string
		msg  interface{}
		ch   uint8
		ok   bool
	}{
		{"note on", types.NoteOn{Channel: 3}, 3, true},
		{"note off", types.NoteOff{Channel: 15}, 15, true},
		{"pitchbend", types.Pitchbend{Channel: 0}, 0, true},
		{"raw has no channel", types.Raw{}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ch, ok := channelOf(tt.msg)
			if ch != tt.ch || ok != tt.ok {
				t.Errorf("channelOf = %d, %v; want %d, %v", ch, ok, tt.ch, tt.ok)
			}
		})
	}
}
