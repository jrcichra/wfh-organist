package server

import (
	"context"
	"encoding/gob"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/fatih/color"
	"github.com/jrcichra/wfh-organist/internal/common"
	"github.com/jrcichra/wfh-organist/internal/recorder"
	"github.com/jrcichra/wfh-organist/internal/state"
	"github.com/jrcichra/wfh-organist/internal/types"
	"gitlab.com/gomidi/midi"
	"gitlab.com/gomidi/midi/writer"
	driver "gitlab.com/gomidi/rtmididrv"
)

type Server struct {
	Profile                string
	MidiPortIn             int
	MidiPortOut            int
	Port                   int
	DontRecord             bool
	state                  *state.State
	notesChan              chan interface{}
	feedbackChannels       map[string]chan interface{}
	feedbackChannelMutex   sync.Mutex
	websocketChannels      map[string]chan interface{}
	websocketsChannelMutex sync.Mutex
	MidiTuxChan            chan types.MidiTuxMessage
	out                    midi.Out
	in                     midi.In
	stopPlaying            context.CancelFunc
	stopPlayingMutex       sync.Mutex
	Feedback               bool
}

func (s *Server) startHTTP() {
	// serve the website
	http.Handle("/", http.FileServer(http.Dir("./gui/dist")))
	// serve favicon (the file lives in gui/src, not in the build output)
	http.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./gui/src/favicon.ico")
	})
	// serve /api
	http.Handle("/api/midi/", s.handleAPI())
	// handle websocket
	http.HandleFunc("/ws", s.wsEndpoint)
	// http listener
	log.Println("HTTP Listening on 8080")
	http.ListenAndServe(":8080", nil)
}

func (s *Server) Run() {

	ctx, cancel := context.WithCancel(context.Background())

	// wait for someone to connect to the server
	l, err := net.Listen("tcp", ":"+strconv.Itoa(s.Port))
	common.Must(err)
	defer l.Close()

	drv, err := driver.New()
	common.Must(err)
	// make sure to close all open ports at the end
	defer drv.Close()

	s.out = common.GetMidiOutput(drv, s.MidiPortOut)

	//send notes listening to a go channel
	s.notesChan = make(chan interface{})
	s.feedbackChannels = make(map[string]chan interface{})
	go s.sendNotes()

	s.websocketChannels = make(map[string]chan interface{})

	// record to a file
	if !s.DontRecord {
		s.in = common.GetMidiInput(drv, s.MidiPortIn)
		common.SetupCloseHandler(cancel, s.out)
		go recorder.Record(ctx, s.in)
	}

	s.state = &state.State{}
	s.state.Open(s.Profile, s.notesChan)

	// also can accept notes from the HTTP API
	go s.startHTTP()

	// keep accepting connections
	for {
		log.Println("Notes listening on", l.Addr())
		c, err := l.Accept()
		if err != nil {
			// a transient accept error must not kill the server
			common.Cont(err)
			time.Sleep(time.Second)
			continue
		}
		log.Println("Notes connection from:", c.RemoteAddr())
		log.Println("Ready to play music!")
		feedbackChan := make(chan interface{})
		key := c.RemoteAddr().String()
		s.feedbackChannelMutex.Lock()
		s.feedbackChannels[key] = feedbackChan
		s.feedbackChannelMutex.Unlock()

		enc := gob.NewEncoder(c)
		ctx2, cancel2 := context.WithCancel(context.Background())
		go func() {
			for {
				select {
				case feedback := <-feedbackChan:
					if s.Feedback {
						err := enc.Encode(types.TCPMessage{Body: feedback})
						common.Cont(err)
					}
				case <-ctx2.Done():
					s.feedbackChannelMutex.Lock()
					delete(s.feedbackChannels, key)
					s.feedbackChannelMutex.Unlock()
					return
				}
			}
		}()
		go func() {
			dec := gob.NewDecoder(c)
			for {
				var t types.TCPMessage
				err := dec.Decode(&t)
				if err != nil {
					// EOF closes cleanly; any other error means the
					// connection is broken, and looping would spin on
					// the same error
					if err != io.EOF {
						common.Cont(err)
					}
					log.Println("Notes connection ended:", c.RemoteAddr())
					cancel2()
					c.Close()
					return
				}
				// send through the channel
				s.notesChan <- t.Body
			}
		}()
	}
}

func (s *Server) sendNotes() {

	// make a writer for each channel
	writers := make([]*writer.Writer, 16)
	var i uint8
	for ; i < 16; i++ {
		writers[i] = writer.New(s.out)
		writers[i].SetChannel(i)
	}

	for {
		input := <-s.notesChan

		// a channel outside 0-15 arriving from the network would panic
		// writers[m.Channel] below (here and on every client that gets the
		// feedback), so drop the message before it goes anywhere
		if ch, ok := channelOf(input); ok && ch > 15 {
			log.Println("Dropping message with channel out of range:", ch)
			continue
		}

		// send it back through all feedback channels - if sending it wouldn't block.
		// Snapshot under the lock: iterating a map while the accept loop writes
		// to it is a fatal runtime error.
		s.feedbackChannelMutex.Lock()
		feedback := make([]chan interface{}, 0, len(s.feedbackChannels))
		for _, ch := range s.feedbackChannels {
			feedback = append(feedback, ch)
		}
		s.feedbackChannelMutex.Unlock()
		for _, ch := range feedback {
			select {
			case ch <- input:
			default:
			}
		}
		// also send it through all the websocket channels - if sending it wouldn't block
		s.websocketsChannelMutex.Lock()
		wss := make([]chan interface{}, 0, len(s.websocketChannels))
		for _, ch := range s.websocketChannels {
			wss = append(wss, ch)
		}
		s.websocketsChannelMutex.Unlock()
		for _, ch := range wss {
			select {
			case ch <- input:
			default:
			}
		}

		// determine the type of message
		switch m := input.(type) {
		case types.NoteOn:
			ms := common.HandleMs(m.Time)
			common.Cont(writer.NoteOn(writers[m.Channel], m.Key, m.Velocity))
			s.MidiTuxChan <- types.MidiTuxMessage{
				Color: color.FgHiGreen,
				T:     m,
				Ms:    ms,
			}
		case types.NoteOff:
			ms := common.HandleMs(m.Time)
			common.Cont(writer.NoteOff(writers[m.Channel], m.Key))
			s.MidiTuxChan <- types.MidiTuxMessage{
				Color: color.FgHiRed,
				T:     m,
				Ms:    ms,
			}
		case types.ProgramChange:
			ms := common.HandleMs(m.Time)
			common.Cont(writer.ProgramChange(writers[m.Channel], m.Program))
			s.MidiTuxChan <- types.MidiTuxMessage{
				Color: color.FgHiYellow,
				T:     m,
				Ms:    ms,
			}
		case types.Aftertouch:
			ms := common.HandleMs(m.Time)
			common.Cont(writer.Aftertouch(writers[m.Channel], m.Pressure))
			s.MidiTuxChan <- types.MidiTuxMessage{
				Color: color.FgHiBlue,
				T:     m,
				Ms:    ms,
			}
		case types.ControlChange:
			ms := common.HandleMs(m.Time)
			common.Cont(writer.ControlChange(writers[m.Channel], m.Controller, m.Value))
			s.MidiTuxChan <- types.MidiTuxMessage{
				Color: color.FgHiMagenta,
				T:     m,
				Ms:    ms,
			}
		case types.NoteOffVelocity:
			ms := common.HandleMs(m.Time)
			common.Cont(writer.NoteOffVelocity(writers[m.Channel], m.Key, m.Velocity))
			s.MidiTuxChan <- types.MidiTuxMessage{
				Color: color.FgYellow,
				T:     m,
				Ms:    ms,
			}
		case types.Pitchbend:
			ms := common.HandleMs(m.Time)
			common.Cont(writer.Pitchbend(writers[m.Channel], m.Value))
			s.MidiTuxChan <- types.MidiTuxMessage{
				Color: color.FgMagenta,
				T:     m,
				Ms:    ms,
			}
		case types.PolyAftertouch:
			ms := common.HandleMs(m.Time)
			common.Cont(writer.PolyAftertouch(writers[m.Channel], m.Key, m.Pressure))
			s.MidiTuxChan <- types.MidiTuxMessage{
				Color: color.FgCyan,
				T:     m,
				Ms:    ms,
			}
		case types.Raw:
			ms := common.HandleMs(m.Time)
			s.MidiTuxChan <- types.MidiTuxMessage{
				Color: color.FgHiBlue,
				T:     m,
				Ms:    ms,
			}
			if common.CheckAllNotesOff(m.Data) {
				// all notes off expansion
				go common.ExpandAllNotesOff(m, ms, s.MidiTuxChan, s.out)
			} else {
				// write the raw bytes to the MIDI device
				_, err := s.out.Write(m.Data)
				common.Cont(err)
			}
		default:
			log.Println("Unknown message type:", m)
		}
	}
}

// channelOf returns the MIDI channel of a message, if it has one.
func channelOf(m interface{}) (uint8, bool) {
	switch v := m.(type) {
	case types.NoteOn:
		return v.Channel, true
	case types.NoteOff:
		return v.Channel, true
	case types.ProgramChange:
		return v.Channel, true
	case types.Aftertouch:
		return v.Channel, true
	case types.ControlChange:
		return v.Channel, true
	case types.NoteOffVelocity:
		return v.Channel, true
	case types.Pitchbend:
		return v.Channel, true
	case types.PolyAftertouch:
		return v.Channel, true
	default:
		return 0, false
	}
}
