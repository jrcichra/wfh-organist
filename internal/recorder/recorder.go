package recorder

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jrcichra/wfh-organist/pkg/timer"
	"gitlab.com/gomidi/midi"
	"gitlab.com/gomidi/midi/midimessage/meta"
	"gitlab.com/gomidi/midi/midimessage/meta/meter"
	"gitlab.com/gomidi/midi/midireader"
	"gitlab.com/gomidi/midi/smf"
	"gitlab.com/gomidi/midi/smf/smfwriter"
	"gitlab.com/gomidi/midi/writer"
)

// https://gitlab.com/gomidi/midi/-/blob/master/examples/liverecord/main.go

type timedMsg struct {
	deltaMicrosecs int64
	data           []byte
}

func Record(ctx context.Context, in midi.In) error {
	resolution := smf.MetricTicks(1920)
	bpm := 120.00

	timer := timer.NewTimer(10 * time.Second)

	var inbf bytes.Buffer
	var outbf bytes.Buffer

	// started is only read and written by the consumer goroutine below
	started := false

	var wr *writer.SMF
	rd := midireader.New(&inbf, nil)
	ch := make(chan timedMsg)

	go func() {
		for {
			select {
			case <-ctx.Done():
				// this thread should end because the program is shutting down
				return
			case tm := <-ch:
				if !started {
					started = true
					// start to write the file on the first note
					log.Println("Recording...")
					timer.Start()
					wr = writer.NewSMF(&outbf, 1, smfwriter.TimeFormat(resolution))
					wr.WriteHeader()
					wr.Write(meta.FractionalBPM(bpm)) // set the initial bpm
					wr.Write(meter.M4_4())            // set the meter if needed
				}
				deltaticks := resolution.FractionalTicks(bpm, time.Duration(tm.deltaMicrosecs)*time.Microsecond)
				wr.SetDelta(deltaticks)
				inbf.Write(tm.data)
				msg, err := rd.Read()
				if err != nil {
					log.Println("Error reading midi message:", err)
					continue
				}
				wr.Write(msg)
			case <-timer.Done():
				log.Println("Recording has timed out")
				if wr != nil {
					wr.Write(meta.EndOfTrack)
					// get the epoch
					file := fmt.Sprintf("recordings/%s.mid", time.Now().Format("2006-01-02__15_04_05"))
					log.Println("Writing to", file)
					os.WriteFile(file, outbf.Bytes(), 0644)
					// reset for a new file when a new note comes in
					started = false
					// reset the buffers
					inbf.Reset()
					outbf.Reset()
				}
				timer.Reset()
			}
		}
	}()

	in.SetListener(func(data []byte, deltaMicrosecs int64) {
		if len(data) == 0 {
			return
		}

		// the header and the started flag are handled by the consumer
		// goroutine, so only the message itself crosses the channel
		timer.Reset()

		ch <- timedMsg{data: data, deltaMicrosecs: deltaMicrosecs}
	})

	// wait here until the program is shutting down
	<-ctx.Done()
	in.StopListening()
	log.Println("Recording routine ended")
	return ctx.Err()
}
