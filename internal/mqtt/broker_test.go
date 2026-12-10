// SPDX-License-Identifier: AGPL-3.0-or-later

package mqtt

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"
)

// TestRealBroker runs against a real broker when HOLDTEMP_TEST_MQTT is set
// (CI starts Mosquitto), e.g. HOLDTEMP_TEST_MQTT=tcp://localhost:1883.
func TestRealBroker(t *testing.T) {
	broker := os.Getenv("HOLDTEMP_TEST_MQTT")
	if broker == "" {
		t.Skip("set HOLDTEMP_TEST_MQTT to run against a real broker")
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prefix := "holdtemp-test/" + time.Now().Format("150405.000000")

	got := make(chan Message, 10)
	ready := make(chan struct{}, 2)
	sub := New(Options{Broker: broker, ClientID: "ht-sub-" + prefix[len(prefix)-6:], Log: log, OnConnect: func() { ready <- struct{}{} }})
	sub.Subscribe(prefix+"/+/state", func(m Message) { got <- m })
	go sub.Run(ctx)
	waitFor(t, ready)

	pubReady := make(chan struct{}, 2)
	pub := New(Options{Broker: broker, ClientID: "ht-pub-" + prefix[len(prefix)-6:], Log: log, OnConnect: func() { pubReady <- struct{}{} },
		Will: &Message{Topic: prefix + "/will/state", Payload: []byte("offline"), QoS: 1, Retain: true}})
	pctx, pcancel := context.WithCancel(ctx)
	go pub.Run(pctx)
	waitFor(t, pubReady)
	time.Sleep(200 * time.Millisecond) // let the subscription settle on the broker

	if err := pub.Publish(prefix+"/walk-in/state", 1, false, []byte(`{"temp_c":3.1}`)); err != nil {
		t.Fatal(err)
	}
	if err := pub.Publish(prefix+"/walk-in/other", 0, false, []byte("ignored")); err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-got:
		if m.Topic != prefix+"/walk-in/state" || string(m.Payload) != `{"temp_c":3.1}` {
			t.Fatalf("got %+v", m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("message not delivered")
	}

	// A retained message reaches a subscriber that connects later.
	if err := pub.Publish(prefix+"/reach-in/state", 0, true, []byte("retained")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	late := make(chan Message, 10)
	lateReady := make(chan struct{}, 2)
	lc := New(Options{Broker: broker, ClientID: "ht-late-" + prefix[len(prefix)-6:], Log: log, OnConnect: func() { lateReady <- struct{}{} }})
	lc.Subscribe(prefix+"/reach-in/state", func(m Message) { late <- m })
	go lc.Run(ctx)
	waitFor(t, lateReady)
	select {
	case m := <-late:
		if string(m.Payload) != "retained" || !m.Retain {
			t.Fatalf("retained %+v", m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("retained message not delivered")
	}
	// Clean up the retained message.
	pub.Publish(prefix+"/reach-in/state", 0, true, nil)
	pcancel()
}

func waitFor(t *testing.T, ch chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatal("not connected to the broker")
	}
}
