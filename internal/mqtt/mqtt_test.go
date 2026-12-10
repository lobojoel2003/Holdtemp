// SPDX-License-Identifier: AGPL-3.0-or-later

package mqtt

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"
)

func TestEncodingMatchesTheSpec(t *testing.T) {
	got := encodeConnect(Options{ClientID: "holdtemp", KeepAlive: 30 * time.Second})
	want := append([]byte{0x10, 20, 0, 4, 'M', 'Q', 'T', 'T', 4, 0x02, 0, 30, 0, 8}, "holdtemp"...)
	if !bytes.Equal(got, want) {
		t.Fatalf("CONNECT\n got % x\nwant % x", got, want)
	}
	got = encodeConnect(Options{ClientID: "c", Username: "u", Password: "p", KeepAlive: time.Minute,
		Will: &Message{Topic: "s", Payload: []byte("offline"), QoS: 1, Retain: true}})
	if got[9] != 0x80|0x40|0x20|0x08|0x04|0x02 {
		t.Fatalf("connect flags %08b", got[9])
	}
	got = encodePublish(Message{Topic: "a/b", Payload: []byte("hi")}, 0)
	if want := []byte{0x30, 7, 0, 3, 'a', '/', 'b', 'h', 'i'}; !bytes.Equal(got, want) {
		t.Fatalf("PUBLISH % x", got)
	}
	got = encodePublish(Message{Topic: "a", Payload: []byte("x"), QoS: 1, Retain: true}, 7)
	if want := []byte{0x33, 6, 0, 1, 'a', 0, 7, 'x'}; !bytes.Equal(got, want) {
		t.Fatalf("PUBLISH qos1 % x", got)
	}
	got = encodeSubscribe(1, []string{"a/#"})
	if want := []byte{0x82, 8, 0, 1, 0, 3, 'a', '/', '#', 0}; !bytes.Equal(got, want) {
		t.Fatalf("SUBSCRIBE % x", got)
	}
	if got := appendLength(nil, 321); !bytes.Equal(got, []byte{0xC1, 0x02}) {
		t.Fatalf("length % x", got)
	}
	big := packet(0x30, make([]byte, 20000))
	typ, _, body, err := readPacket(bufio.NewReader(bytes.NewReader(big)))
	if err != nil || typ != typePublish || len(body) != 20000 {
		t.Fatalf("round trip %d %d %v", typ, len(body), err)
	}
	if _, _, _, err := readPacket(bufio.NewReader(bytes.NewReader([]byte{0x30, 0xFF, 0xFF, 0xFF, 0x7F}))); err == nil {
		t.Fatal("256 MB packet accepted")
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		f, t string
		want bool
	}{
		{"holdtemp/readings/+", "holdtemp/readings/AABB", true},
		{"holdtemp/readings/+", "holdtemp/readings/a/b", false},
		{"home/+/BTtoMQTT/+", "home/TheengsGateway/BTtoMQTT/A4C1", true},
		{"ruuvi/#", "ruuvi/gw/tag", true},
		{"ruuvi/#", "ruuvi", true},
		{"#", "$SYS/x", false},
		{"a/b", "a/b", true},
		{"a/b", "a/b/c", false},
	} {
		if got := Match(c.f, c.t); got != c.want {
			t.Errorf("Match(%q, %q) = %v", c.f, c.t, got)
		}
	}
	for _, bad := range []string{"", "a/#/b", "a/b#", "a+/b"} {
		if validFilter(bad) == nil {
			t.Errorf("filter %q accepted", bad)
		}
	}
	for _, b := range []string{"ws://x", "mqtt", "http://x:1"} {
		if ValidateBroker(b) == nil {
			t.Errorf("broker %q accepted", b)
		}
	}
	if addr, tls, _, _ := parseBroker("ssl://broker.example"); addr != "broker.example:8883" || !tls {
		t.Fatal(addr, tls)
	}
}

// fakeBroker accepts connections and records what the client sends.
type fakeBroker struct {
	t       *testing.T
	ln      net.Listener
	mu      sync.Mutex
	conns   []net.Conn
	arrived chan string // "CONNECT client-id", "SUBSCRIBE filter", "PUBLISH topic payload", "PUBACK", "DISCONNECT"
}

func newFakeBroker(t *testing.T) *fakeBroker {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b := &fakeBroker{t: t, ln: ln, arrived: make(chan string, 100)}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			b.mu.Lock()
			b.conns = append(b.conns, c)
			b.mu.Unlock()
			go b.serve(c)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return b
}

func (b *fakeBroker) note(s string) { b.arrived <- s }

func (b *fakeBroker) serve(c net.Conn) {
	r := bufio.NewReader(c)
	for {
		typ, flags, body, err := readPacket(r)
		if err != nil {
			return
		}
		switch typ {
		case typeConnect:
			id := string(body[12 : 12+int(body[11])])
			b.note("CONNECT " + id)
			c.Write([]byte{typeConnack << 4, 2, 0, 0})
		case typeSubscribe:
			n := int(body[2])<<8 | int(body[3])
			b.note("SUBSCRIBE " + string(body[4:4+n]))
			c.Write([]byte{typeSuback << 4, 3, body[0], body[1], 0})
		case typePublish:
			m, _, _ := decodePublish(flags, body)
			b.note("PUBLISH " + m.Topic + " " + string(m.Payload))
		case typePuback:
			b.note("PUBACK")
		case typePingreq:
			c.Write([]byte{typePingresp << 4, 0})
		case typeDisconnect:
			b.note("DISCONNECT")
			return
		}
	}
}

func (b *fakeBroker) send(pkt []byte) {
	b.mu.Lock()
	c := b.conns[len(b.conns)-1]
	b.mu.Unlock()
	c.Write(pkt)
}

func (b *fakeBroker) dropAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.conns {
		c.Close()
	}
}

func (b *fakeBroker) expect(want string) {
	b.t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case got := <-b.arrived:
			if got == want {
				return
			}
		case <-deadline:
			b.t.Fatalf("broker never saw %q", want)
		}
	}
}

func TestClientAgainstFakeBroker(t *testing.T) {
	b := newFakeBroker(t)
	got := make(chan Message, 10)
	connects := make(chan struct{}, 10)
	c := New(Options{Broker: "tcp://" + b.ln.Addr().String(), ClientID: "hub", KeepAlive: time.Second,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), OnConnect: func() { connects <- struct{}{} }})
	if err := c.Publish("x", 0, false, nil); err != ErrNotConnected {
		t.Fatalf("publish offline: %v", err)
	}
	c.Subscribe("holdtemp/readings/+", func(m Message) { got <- m })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()

	b.expect("CONNECT hub")
	b.expect("SUBSCRIBE holdtemp/readings/+")
	<-connects
	b.send(encodePublish(Message{Topic: "holdtemp/readings/AABB", Payload: []byte(`{"temp_c":3}`), QoS: 1}, 9))
	b.expect("PUBACK")
	if m := <-got; m.Topic != "holdtemp/readings/AABB" || string(m.Payload) != `{"temp_c":3}` {
		t.Fatalf("message %+v", m)
	}
	b.send(encodePublish(Message{Topic: "other/topic", Payload: []byte("x")}, 0))
	if err := c.Publish("holdtemp/state/walk-in", 1, true, []byte("ok")); err != nil {
		t.Fatal(err)
	}
	b.expect("PUBLISH holdtemp/state/walk-in ok")
	select {
	case m := <-got:
		t.Fatalf("unsubscribed topic delivered: %+v", m)
	default:
	}

	// The broker restarts: the client reconnects and subscribes again.
	b.dropAll()
	b.expect("CONNECT hub")
	b.expect("SUBSCRIBE holdtemp/readings/+")
	<-connects

	// Keep-alive pings keep an idle connection open.
	time.Sleep(2500 * time.Millisecond)
	if !c.Connected() {
		t.Fatal("idle connection dropped")
	}

	cancel()
	b.expect("DISCONNECT")
	<-done
}

func TestRefusedConnection(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		readPacket(bufio.NewReader(c))
		c.Write([]byte{typeConnack << 4, 2, 0, 5})
	}()
	c := New(Options{Broker: "tcp://" + ln.Addr().String(), ClientID: "x"})
	err := c.session(context.Background(), func() {})
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("not authorized")) {
		t.Fatalf("err %v", err)
	}
}
