package server

import (
	"net"
	"testing"
	"time"

	"github.com/deepch/vdk/av"
	"github.com/deepch/vdk/av/relay"
	"github.com/deepch/vdk/format/rtmp"
)

func TestProjectCodecs(t *testing.T) {
	video := h264(t)
	audio := aac(t)
	out, remap := projectCodecs([]av.CodecData{audio, video}, true)
	if len(out) != 1 || out[0].Type() != av.H264 || remap[0] != -1 || remap[1] != 0 {
		t.Fatalf("disable audio: out=%v remap=%v", out, remap)
	}
	out, remap = projectCodecs([]av.CodecData{audio, video}, false)
	if len(out) != 2 || remap[0] != 0 || remap[1] != 1 {
		t.Fatalf("keep audio: out=%d remap=%v", len(out), remap)
	}
}

func TestDialRejectsNonRTMP(t *testing.T) {
	_, err := Dial(relay.Config{URL: "rtsp://127.0.0.1/live"})
	if err == nil {
		t.Fatal("rtsp URL accepted")
	}
}

func TestDialUnreachable(t *testing.T) {
	_, err := Dial(relay.Config{URL: "rtmp://127.0.0.1:1/live/none"})
	if err == nil {
		t.Fatal("unreachable publisher accepted")
	}
}

// TestDialReadsLocalPublisher plays a stream from an in-process RTMP server.
// No camera: format/rtmp publishes one H.264 access unit to itself.
func TestDialReadsLocalPublisher(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	pubc := make(chan *rtmp.Conn, 1)
	srv := &rtmp.Server{Addr: addr, HandlePlay: func(c *rtmp.Conn) { pubc <- c }}
	go srv.ListenAndServe()
	waitListen(t, addr)

	errc := make(chan error, 1)
	var src relay.Source
	go func() {
		s, err := Dial(relay.Config{URL: "rtmp://" + addr + "/live/cam", DisableAudio: true})
		if err != nil {
			errc <- err
			return
		}
		src = s
		errc <- nil
	}()

	var pub *rtmp.Conn
	select {
	case pub = <-pubc:
	case err := <-errc:
		t.Fatalf("dial: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("publisher was not asked to play")
	}
	defer pub.Close()

	codecs := []av.CodecData{h264(t), aac(t)}
	if err := pub.WriteHeader(codecs); err != nil {
		t.Fatal(err)
	}
	// WriteHeader leaves tags in the buffer. WriteTrailer only flushes.
	if err := pub.WriteTrailer(); err != nil {
		t.Fatal(err)
	}
	// format/rtmp's FLV prober ignores onMetaData and reports codecs only
	// after MaxProbePacketCount AV tags when HasVideo was never set.
	for i := 0; i < 30; i++ {
		pkt := av.Packet{
			Idx:        0,
			Data:       []byte{0, 0, 0, 5, 0x65, 0x88, 0x84, 0x00, 0x33},
			IsKeyFrame: true,
			Time:       time.Duration(i+1) * 40 * time.Millisecond,
		}
		if err := pub.WritePacket(pkt); err != nil {
			t.Fatal(err)
		}
	}

	select {
	case err := <-errc:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("client did not finish setup")
	}
	defer src.Close()

	got := src.Codecs()
	if len(got) != 1 || got[0].Type() != av.H264 {
		t.Fatalf("codecs = %v, want video only", got)
	}
	select {
	case p := <-src.Packets():
		if p.Idx != 0 || !p.IsKeyFrame || len(p.Data) == 0 {
			t.Fatalf("packet = %+v", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no packet")
	}
}

func waitListen(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			c.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("rtmp server %s: %v", addr, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
