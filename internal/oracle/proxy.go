package oracle

// The lab's network: a Wisp (v1) server that opens one thing only, the
// Oracle listener. In the lab the name "oracle", port 1521, is the database;
// every other connection is refused. unkernel's wispBackend speaks to it from
// the browser and from the server's checker VMs.
//
// Wisp v1: packets are type (1 byte), stream id (4 bytes, little endian),
// payload. 1 CONNECT (kind, port, host), 2 DATA, 3 CONTINUE (buffer left),
// 4 CLOSE (reason). The server starts with CONTINUE on stream 0.

import (
	"context"
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	wispConnect  = 1
	wispData     = 2
	wispContinue = 3
	wispClose    = 4

	closeVoluntary   = 0x02
	closeUnreachable = 0x42
	closeRefused     = 0x44
	closeBlocked     = 0x48

	wispBuffer  = 128     // packets a client may send before it waits for CONTINUE
	maxStreams  = 8       // open connections per lab
	readLimit   = 1 << 20 // largest packet from the client
	idleTimeout = 2 * time.Hour
)

// Host is the database's name in the lab.
const Host = "oracle"

// Serve runs one lab's network over ws until it closes.
func (m *Manager) Serve(ctx context.Context, ws *websocket.Conn) {
	ws.SetReadLimit(readLimit)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wmu sync.Mutex
	send := func(typ byte, id uint32, payload []byte) {
		p := make([]byte, 5+len(payload))
		p[0] = typ
		binary.LittleEndian.PutUint32(p[1:], id)
		copy(p[5:], payload)
		wmu.Lock()
		defer wmu.Unlock()
		wctx, c := context.WithTimeout(ctx, 30*time.Second)
		defer c()
		if err := ws.Write(wctx, websocket.MessageBinary, p); err != nil {
			cancel()
		}
	}
	credit := func(id uint32) {
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, wispBuffer)
		send(wispContinue, id, b)
	}
	closeStream := func(id uint32, reason byte) { send(wispClose, id, []byte{reason}) }

	type stream struct {
		in   chan []byte // data from the lab, written in order by the stream's goroutine
		got  int
		once sync.Once
		conn net.Conn
		mu   sync.Mutex
	}
	streams := map[uint32]*stream{}
	var smu sync.Mutex
	drop := func(id uint32) {
		smu.Lock()
		st := streams[id]
		delete(streams, id)
		if st != nil {
			st.once.Do(func() { close(st.in) })
		}
		smu.Unlock()
		if st != nil {
			st.mu.Lock()
			if st.conn != nil {
				st.conn.Close()
			}
			st.mu.Unlock()
		}
	}
	defer func() {
		smu.Lock()
		ids := make([]uint32, 0, len(streams))
		for id := range streams {
			ids = append(ids, id)
		}
		smu.Unlock()
		for _, id := range ids {
			drop(id)
		}
	}()

	credit(0)
	for {
		rctx, c := context.WithTimeout(ctx, idleTimeout)
		typ, data, err := ws.Read(rctx)
		c()
		if err != nil {
			return
		}
		if typ != websocket.MessageBinary || len(data) < 5 {
			continue
		}
		id := binary.LittleEndian.Uint32(data[1:5])
		payload := data[5:]
		switch data[0] {
		case wispConnect:
			if len(payload) < 3 {
				closeStream(id, closeBlocked)
				continue
			}
			kind, port := payload[0], binary.LittleEndian.Uint16(payload[1:3])
			host := strings.ToLower(strings.TrimSpace(string(payload[3:])))
			smu.Lock()
			n, dup := len(streams), streams[id] != nil
			smu.Unlock()
			if kind != 1 || host != Host || port != 1521 || dup || n >= maxStreams {
				closeStream(id, closeBlocked)
				continue
			}
			st := &stream{in: make(chan []byte, wispBuffer*2)}
			smu.Lock()
			streams[id] = st
			smu.Unlock()
			go func(id uint32, st *stream) {
				conn, err := net.DialTimeout("tcp", m.Addr, 5*time.Second)
				if err != nil {
					drop(id)
					closeStream(id, closeUnreachable)
					return
				}
				st.mu.Lock()
				st.conn = conn
				st.mu.Unlock()
				// Database -> lab.
				go func() {
					buf := make([]byte, 32<<10)
					for {
						k, err := conn.Read(buf)
						if k > 0 {
							send(wispData, id, buf[:k])
						}
						if err != nil {
							smu.Lock()
							_, open := streams[id]
							smu.Unlock()
							if open {
								drop(id)
								closeStream(id, closeVoluntary)
							}
							return
						}
					}
				}()
				// Lab -> database.
				for p := range st.in {
					conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
					if _, err := conn.Write(p); err != nil {
						drop(id)
						closeStream(id, closeRefused)
						return
					}
				}
			}(id, st)
		case wispData:
			// Sent under the lock: drop closes the channel under it too.
			smu.Lock()
			st := streams[id]
			full, refill := false, false
			if st != nil {
				st.got++
				refill = st.got%(wispBuffer/2) == 0
				select {
				case st.in <- append([]byte(nil), payload...):
				default: // the client ignored its credit
					full = true
				}
			}
			smu.Unlock()
			switch {
			case full:
				drop(id)
				closeStream(id, closeRefused)
			case refill:
				credit(id)
			}
		case wispClose:
			drop(id)
		}
	}
}
