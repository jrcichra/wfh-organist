package server

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jrcichra/wfh-organist/internal/types"
	"github.com/tidwall/gjson"
)

// https://tutorialedge.net/golang/go-websocket-tutorial/

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

// how often to ping so dead connections are noticed and cleaned up
const wsPingInterval = 54 * time.Second

func (s *Server) wsEndpoint(w http.ResponseWriter, r *http.Request) {
	upgrader.CheckOrigin = func(r *http.Request) bool { return true }
	// upgrade this connection to a WebSocket
	// connection
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println(err)
		return
	}
	key := ws.RemoteAddr().String()
	log.Println("Websocket Client Connected!", key)

	// a peer that vanishes without closing would otherwise hold this
	// connection (and its channel in the map) forever
	ws.SetReadDeadline(time.Now().Add(2 * wsPingInterval))
	ws.SetPongHandler(func(appData string) error {
		ws.SetReadDeadline(time.Now().Add(2 * wsPingInterval))
		return nil
	})

	ch := make(chan interface{})
	s.websocketsChannelMutex.Lock()
	s.websocketChannels[key] = ch
	s.websocketsChannelMutex.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	// when the connection ends, drop its channel so sendNotes does not keep
	// a dead reference, and close the socket
	defer func() {
		s.websocketsChannelMutex.Lock()
		delete(s.websocketChannels, key)
		s.websocketsChannelMutex.Unlock()
		cancel()
		ws.Close()
	}()

	go func() {
		for {
			select {
			case note := <-ch:
				ws.WriteJSON(note)
			case <-ctx.Done():
				return
			}
		}
	}()
	// ping periodically so the read deadline above fires on dead peers
	go func() {
		ticker := time.NewTicker(wsPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
					ws.Close() // unblock the reader so cleanup runs now
					cancel()
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	s.reader(ws, cancel)
}

func (s *Server) reader(conn *websocket.Conn, cancel context.CancelFunc) {
	for {
		// read in a message
		_, p, err := conn.ReadMessage()
		if err != nil {
			log.Println(err)
			cancel()
			return
		}
		json := string(p)

		// extract fields
		typ := gjson.Get(json, "type")

		switch typ.String() {
		case "noteOn":
			s.notesChan <- types.NoteOn{
				Time:     time.Now(),
				Key:      uint8(gjson.Get(json, "key").Uint()),
				Velocity: uint8(gjson.Get(json, "velocity").Uint()),
				Channel:  uint8(gjson.Get(json, "channel").Uint()),
			}
		case "noteOff":
			s.notesChan <- types.NoteOff{
				Time:    time.Now(),
				Key:     uint8(gjson.Get(json, "key").Uint()),
				Channel: uint8(gjson.Get(json, "channel").Uint()),
			}
		default:
			log.Println("Unknown message type:", typ.String())
		}
	}
}
