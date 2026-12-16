package client

import (
	"context"
	"encoding/gob"
	"net"
	"testing"
	"time"

	"github.com/jrcichra/wfh-organist/internal/common"
	"github.com/jrcichra/wfh-organist/internal/types"
)

// A chord arrives as several messages at once. The send loop must encode
// them one at a time, in order: the old goroutine-per-message design
// interleaved gob bytes on the wire (the race detector catches that) and
// could reorder notes.
func TestSendNotesClientEncodesInOrder(t *testing.T) {
	common.RegisterGobTypes()

	clientEnd, serverEnd := net.Pipe()
	notesChan := make(chan interface{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sendNotesClient(ctx, clientEnd, 0, notesChan, nil, true)

	const count = 10
	decoded := make(chan types.Raw, count)
	go func() {
		defer close(decoded)
		dec := gob.NewDecoder(serverEnd)
		for i := 0; i < count; i++ {
			var msg types.TCPMessage
			if err := dec.Decode(&msg); err != nil {
				t.Errorf("decode %d: %v", i, err)
				return
			}
			raw, ok := msg.Body.(types.Raw)
			if !ok {
				t.Errorf("decode %d: got %T, want types.Raw", i, msg.Body)
				return
			}
			decoded <- raw
		}
	}()

	for i := 0; i < count; i++ {
		notesChan <- types.Raw{Time: time.Now(), Data: []byte{byte(i)}}
	}
	for i := 0; i < count; i++ {
		select {
		case raw, ok := <-decoded:
			if !ok {
				t.Fatalf("decoder stopped after %d messages", i)
			}
			if len(raw.Data) != 1 || raw.Data[0] != byte(i) {
				t.Errorf("message %d out of order or corrupted: %x", i, raw.Data)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for message %d", i)
		}
	}
}
