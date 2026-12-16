package common

import "testing"

func TestCheckAllNotesOff(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want bool
	}{
		{"all notes off swell", []byte{0xb0, 0x7b, 0x00}, true},
		{"all notes off great", []byte{0xb1, 0x7b, 0x00}, true},
		{"all notes off pedal", []byte{0xb2, 0x7b, 0x00}, true},
		{"other controller", []byte{0xb0, 0x7b, 0x01}, false},
		{"note on", []byte{0x90, 0x3c, 0x64}, false},
		{"short data used to panic", []byte{0x7f}, false},
		{"empty data used to panic", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckAllNotesOff(tt.data); got != tt.want {
				t.Errorf("CheckAllNotesOff(%x) = %v, want %v", tt.data, got, tt.want)
			}
		})
	}
}
