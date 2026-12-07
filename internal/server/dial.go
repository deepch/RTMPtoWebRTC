package server

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/deepch/vdk/av"
	"github.com/deepch/vdk/av/relay"
	"github.com/deepch/vdk/format/rtmp"
)

// RTMP timeouts. Same bounds as vdk av/relay uses for RTSP: a dial that
// hangs and a publisher that never sends codecs must not block a viewer
// forever.
const (
	dialTimeout  = 3 * time.Second
	setupTimeout = 10 * time.Second
)

// Dial opens an RTMP or RTMPS play session as a relay.Source.
// av/relay's default dialer speaks RTSP only (DialRTSP). format/rtmp is the
// client this process uses, in the same shape: codecs, a packet channel and
// a stop signal. The hub then fans packets out and the WebRTC muxer writes
// them, as it does for RTSP in RTSPtoWebRTC.
func Dial(cfg relay.Config) (relay.Source, error) {
	// format/rtmp has one package-level debug flag, not one per connection.
	if cfg.Debug {
		rtmp.Debug = true
	}
	conn, err := dialConn(cfg.URL, dialTimeout, cfg.InsecureTLS)
	if err != nil {
		return nil, fmt.Errorf("rtmp %s: %w", redact(cfg.URL), err)
	}

	type result struct {
		codecs []av.CodecData
		err    error
	}
	done := make(chan result, 1)
	go func() {
		codecs, err := conn.Streams()
		done <- result{codecs, err}
	}()
	var r result
	select {
	case r = <-done:
	case <-time.After(setupTimeout):
		conn.Close()
		<-done
		return nil, fmt.Errorf("rtmp %s: setup timed out", redact(cfg.URL))
	}
	if r.err != nil {
		conn.Close()
		return nil, fmt.Errorf("rtmp %s: %w", redact(cfg.URL), r.err)
	}

	codecs, remap := projectCodecs(r.codecs, cfg.DisableAudio)
	s := &session{
		conn:    conn,
		codecs:  codecs,
		remap:   remap,
		packets: make(chan *av.Packet, 64),
		signals: make(chan int, 4),
		done:    make(chan struct{}),
	}
	go s.read()
	return s, nil
}

// dialConn connects and leaves the RTMP handshake to Streams/ReadPacket.
// rtmps with insecure accepts any certificate; otherwise the name is checked.
func dialConn(raw string, timeout time.Duration, insecure bool) (*rtmp.Conn, error) {
	u, err := rtmp.ParseURL(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "rtmp" && u.Scheme != "rtmps" {
		return nil, fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}
	d := net.Dialer{Timeout: timeout}
	var nc net.Conn
	if u.Scheme == "rtmps" {
		td := tls.Dialer{NetDialer: &d, Config: &tls.Config{
			ServerName:         u.Hostname(),
			InsecureSkipVerify: insecure,
		}}
		nc, err = td.Dial("tcp", u.Host)
	} else {
		nc, err = d.Dial("tcp", u.Host)
	}
	if err != nil {
		return nil, err
	}
	conn := rtmp.NewConn(nc)
	conn.URL = u
	return conn, nil
}

// projectCodecs drops audio when the stream asks for it and returns the
// original index of each kept codec. Packet.Idx from format/rtmp indexes
// the publisher's list, so the reader remaps it onto the list the hub sees.
func projectCodecs(codecs []av.CodecData, disableAudio bool) (out []av.CodecData, remap []int) {
	remap = make([]int, len(codecs))
	for i, c := range codecs {
		remap[i] = -1
		if disableAudio && (c == nil || !c.Type().IsVideo()) {
			continue
		}
		remap[i] = len(out)
		out = append(out, c)
	}
	return out, remap
}

// redact hides the password of an RTMP URL for logs and errors.
func redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "rtmp URL"
	}
	return u.Redacted()
}

// session is one playing RTMP connection.
type session struct {
	mu     sync.Mutex
	conn   *rtmp.Conn
	codecs []av.CodecData
	remap  []int

	packets chan *av.Packet
	signals chan int
	done    chan struct{}
	once    sync.Once
}

func (s *session) read() {
	for {
		pkt, err := s.conn.ReadPacket()
		if err != nil {
			s.signal(relay.SignalStop)
			return
		}
		idx := int(pkt.Idx)
		if idx < 0 || idx >= len(s.remap) || s.remap[idx] < 0 {
			continue
		}
		pkt.Idx = int8(s.remap[idx])
		cp := pkt
		select {
		case s.packets <- &cp:
		case <-s.done:
			return
		}
	}
}

func (s *session) signal(sig int) {
	select {
	case s.signals <- sig:
	case <-s.done:
	}
}

func (s *session) Codecs() []av.CodecData {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.codecs)
}

func (s *session) Packets() <-chan *av.Packet { return s.packets }
func (s *session) Signals() <-chan int        { return s.signals }

// Close ends the session. Closing the socket unblocks ReadPacket.
func (s *session) Close() {
	s.once.Do(func() {
		close(s.done)
		s.mu.Lock()
		c := s.conn
		s.mu.Unlock()
		if c != nil {
			c.Close()
		}
	})
}
