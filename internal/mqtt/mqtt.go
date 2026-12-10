// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mqtt is a small MQTT 3.1.1 client: connect (plain TCP or TLS),
// subscribe at QoS 0, publish at QoS 0 or 1, keep-alive, last will, and
// automatic reconnection with resubscription. It has no dependencies, which
// keeps websocket and other transports out of the hub.
package mqtt

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Packet types.
const (
	typeConnect      = 1
	typeConnack      = 2
	typePublish      = 3
	typePuback       = 4
	typeSubscribe    = 8
	typeSuback       = 9
	typePingreq      = 12
	typePingresp     = 13
	typeDisconnect   = 14
	maxPacket        = 1 << 20 // larger packets end the connection
	defaultKeepAlive = 30 * time.Second
)

// ErrNotConnected is returned by Publish while the client is offline.
var ErrNotConnected = errors.New("mqtt: not connected")

// Message is an application message.
type Message struct {
	Topic   string
	Payload []byte
	QoS     byte
	Retain  bool
}

// Handler receives messages for a subscription.
type Handler func(Message)

// Options configure a Client.
type Options struct {
	Broker    string // tcp://host:1883, mqtt://, ssl://, tls:// or mqtts://host:8883
	ClientID  string
	Username  string
	Password  string
	KeepAlive time.Duration
	Will      *Message
	TLS       *tls.Config
	// OnConnect runs after every successful (re)connection.
	OnConnect func()
	Log       *slog.Logger
	// Dial replaces the network dialer (tests).
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
}

type subscription struct {
	filter  string
	handler Handler
}

// Client is an MQTT client. Create it with New and start it with Run.
type Client struct {
	o Options

	mu       sync.Mutex
	subs     []subscription
	conn     net.Conn
	w        *bufio.Writer
	nextID   uint16
	lastSend time.Time
}

// New returns a client; nothing is dialled until Run.
func New(o Options) *Client {
	if o.KeepAlive <= 0 {
		o.KeepAlive = defaultKeepAlive
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	return &Client{o: o}
}

// ValidateBroker checks a broker URL.
func ValidateBroker(broker string) error {
	_, _, _, err := parseBroker(broker)
	return err
}

func parseBroker(broker string) (addr string, useTLS bool, host string, err error) {
	u, err := url.Parse(broker)
	if err != nil || u.Host == "" {
		return "", false, "", fmt.Errorf("mqtt: broker %q is not a URL like tcp://host:1883", broker)
	}
	port := "1883"
	switch strings.ToLower(u.Scheme) {
	case "tcp", "mqtt":
	case "ssl", "tls", "mqtts":
		useTLS, port = true, "8883"
	default:
		return "", false, "", fmt.Errorf("mqtt: unsupported broker scheme %q (use tcp:// or ssl://)", u.Scheme)
	}
	if u.Port() != "" {
		port = u.Port()
	}
	return net.JoinHostPort(u.Hostname(), port), useTLS, u.Hostname(), nil
}

// Subscribe registers a handler for a topic filter (with + and #
// wildcards). It is (re)sent to the broker on every connection.
func (c *Client) Subscribe(filter string, h Handler) error {
	if err := validFilter(filter); err != nil {
		return err
	}
	c.mu.Lock()
	c.subs = append(c.subs, subscription{filter: filter, handler: h})
	connected := c.conn != nil
	c.mu.Unlock()
	if connected {
		return c.sendSubscribe([]string{filter})
	}
	return nil
}

// Connected reports whether the client has a live connection.
func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil
}

// Publish sends a message at QoS 0 or 1 (QoS 1 is sent without waiting
// for the acknowledgement).
func (c *Client) Publish(topic string, qos byte, retain bool, payload []byte) error {
	if qos > 1 {
		qos = 1
	}
	if topic == "" || strings.ContainsAny(topic, "+#") {
		return fmt.Errorf("mqtt: bad topic %q", topic)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return ErrNotConnected
	}
	var id uint16
	if qos > 0 {
		id = c.packetID()
	}
	return c.writeLocked(encodePublish(Message{Topic: topic, Payload: payload, QoS: qos, Retain: retain}, id))
}

func (c *Client) packetID() uint16 {
	c.nextID++
	if c.nextID == 0 {
		c.nextID = 1
	}
	return c.nextID
}

func (c *Client) writeLocked(pkt []byte) error {
	if c.conn == nil {
		return ErrNotConnected
	}
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.w.Write(pkt); err != nil {
		return err
	}
	c.lastSend = time.Now()
	return c.w.Flush()
}

func (c *Client) sendSubscribe(filters []string) error {
	if len(filters) == 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writeLocked(encodeSubscribe(c.packetID(), filters))
}

// Run connects and stays connected until ctx is done, reconnecting with
// backoff. On exit it sends DISCONNECT, so the will is not published.
func (c *Client) Run(ctx context.Context) {
	backoff := time.Second
	connectedOnce := false
	for ctx.Err() == nil {
		err := c.session(ctx, func() { backoff = time.Second; connectedOnce = true })
		if ctx.Err() != nil {
			return
		}
		if connectedOnce {
			c.o.Log.Warn("mqtt connection lost, reconnecting", "broker", c.o.Broker, "err", err, "in", backoff)
		} else {
			c.o.Log.Warn("mqtt connect failed, retrying", "broker", c.o.Broker, "err", err, "in", backoff)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff *= 2; backoff > time.Minute {
			backoff = time.Minute
		}
	}
}

// session runs one connection until it fails or ctx ends.
func (c *Client) session(ctx context.Context, connected func()) error {
	addr, useTLS, host, err := parseBroker(c.o.Broker)
	if err != nil {
		return err
	}
	dial := c.o.Dial
	if dial == nil {
		d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
		dial = d.DialContext
	}
	conn, err := dial(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	if useTLS {
		cfg := c.o.TLS
		if cfg == nil {
			cfg = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		cfg = cfg.Clone()
		if cfg.ServerName == "" {
			cfg.ServerName = host
		}
		tc := tls.Client(conn, cfg)
		hctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := tc.HandshakeContext(hctx)
		cancel()
		if err != nil {
			conn.Close()
			return err
		}
		conn = tc
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)

	// CONNECT / CONNACK
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := w.Write(encodeConnect(c.o)); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	typ, _, body, err := readPacket(r)
	if err != nil {
		return err
	}
	if typ != typeConnack || len(body) < 2 {
		return fmt.Errorf("mqtt: expected CONNACK, got packet type %d", typ)
	}
	if body[1] != 0 {
		return fmt.Errorf("mqtt: broker refused connection: %s", connackReason(body[1]))
	}
	conn.SetDeadline(time.Time{})

	c.mu.Lock()
	c.conn, c.w, c.lastSend = conn, w, time.Now()
	filters := make([]string, 0, len(c.subs))
	for _, s := range c.subs {
		filters = append(filters, s.filter)
	}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.conn, c.w = nil, nil
		c.mu.Unlock()
	}()
	connected()
	c.o.Log.Info("mqtt connected", "broker", c.o.Broker)
	if err := c.sendSubscribe(filters); err != nil {
		return err
	}
	if c.o.OnConnect != nil {
		c.o.OnConnect()
	}

	// Keep-alive and shutdown.
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(c.o.KeepAlive / 2)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				c.mu.Lock()
				c.writeLocked([]byte{typeDisconnect << 4, 0})
				c.mu.Unlock()
				conn.Close()
				return
			case <-t.C:
				c.mu.Lock()
				if time.Since(c.lastSend) >= c.o.KeepAlive/2 {
					c.writeLocked([]byte{typePingreq << 4, 0})
				}
				c.mu.Unlock()
			}
		}
	}()

	for {
		conn.SetReadDeadline(time.Now().Add(c.o.KeepAlive * 3 / 2))
		typ, flags, body, err := readPacket(r)
		if err != nil {
			return err
		}
		switch typ {
		case typePublish:
			m, id, err := decodePublish(flags, body)
			if err != nil {
				return err
			}
			if m.QoS == 1 {
				c.mu.Lock()
				c.writeLocked([]byte{typePuback << 4, 2, byte(id >> 8), byte(id)})
				c.mu.Unlock()
			}
			c.dispatch(m)
		case typeSuback:
			if len(body) >= 3 {
				for _, rc := range body[2:] {
					if rc == 0x80 {
						c.o.Log.Error("mqtt broker refused a subscription")
					}
				}
			}
		case typePuback, typePingresp:
		default:
			return fmt.Errorf("mqtt: unexpected packet type %d", typ)
		}
	}
}

func (c *Client) dispatch(m Message) {
	c.mu.Lock()
	var hs []Handler
	for _, s := range c.subs {
		if Match(s.filter, m.Topic) {
			hs = append(hs, s.handler)
		}
	}
	c.mu.Unlock()
	for _, h := range hs {
		h(m)
	}
}

func connackReason(code byte) string {
	switch code {
	case 1:
		return "unacceptable protocol version"
	case 2:
		return "client identifier rejected"
	case 3:
		return "server unavailable"
	case 4:
		return "bad user name or password"
	case 5:
		return "not authorized"
	}
	return fmt.Sprintf("code %d", code)
}

// Match reports whether a topic matches a filter with + and # wildcards.
// Topics starting with $ only match filters that start with $ too.
func Match(filter, topic string) bool {
	if strings.HasPrefix(topic, "$") && !strings.HasPrefix(filter, "$") {
		return false
	}
	fs, ts := strings.Split(filter, "/"), strings.Split(topic, "/")
	for i, f := range fs {
		if f == "#" {
			return true
		}
		if i >= len(ts) {
			return false
		}
		if f != "+" && f != ts[i] {
			return false
		}
	}
	return len(fs) == len(ts)
}

// ValidateFilter checks a subscription topic filter.
func ValidateFilter(f string) error { return validFilter(f) }

func validFilter(f string) error {
	if f == "" {
		return errors.New("mqtt: empty topic filter")
	}
	parts := strings.Split(f, "/")
	for i, p := range parts {
		if strings.Contains(p, "#") && (p != "#" || i != len(parts)-1) {
			return fmt.Errorf("mqtt: bad topic filter %q: # must be a whole, final level", f)
		}
		if strings.Contains(p, "+") && p != "+" {
			return fmt.Errorf("mqtt: bad topic filter %q: + must be a whole level", f)
		}
	}
	return nil
}

// ---------- encoding ----------

func appendString(b []byte, s string) []byte {
	b = binary.BigEndian.AppendUint16(b, uint16(len(s)))
	return append(b, s...)
}

func appendBytes(b, p []byte) []byte {
	b = binary.BigEndian.AppendUint16(b, uint16(len(p)))
	return append(b, p...)
}

func appendLength(b []byte, n int) []byte {
	for {
		d := byte(n % 128)
		n /= 128
		if n > 0 {
			d |= 0x80
		}
		b = append(b, d)
		if n == 0 {
			return b
		}
	}
}

func packet(header byte, body []byte) []byte {
	out := append([]byte{header}, appendLength(nil, len(body))...)
	return append(out, body...)
}

func encodeConnect(o Options) []byte {
	body := appendString(nil, "MQTT")
	body = append(body, 4) // protocol level 3.1.1
	flags := byte(0x02)    // clean session
	if o.Will != nil {
		flags |= 0x04 | (o.Will.QoS&0x03)<<3
		if o.Will.Retain {
			flags |= 0x20
		}
	}
	if o.Username != "" {
		flags |= 0x80
		if o.Password != "" {
			flags |= 0x40
		}
	}
	body = append(body, flags)
	ka := o.KeepAlive
	if ka <= 0 {
		ka = defaultKeepAlive
	}
	body = binary.BigEndian.AppendUint16(body, uint16(ka/time.Second))
	body = appendString(body, o.ClientID)
	if o.Will != nil {
		body = appendString(body, o.Will.Topic)
		body = appendBytes(body, o.Will.Payload)
	}
	if o.Username != "" {
		body = appendString(body, o.Username)
		if o.Password != "" {
			body = appendString(body, o.Password)
		}
	}
	return packet(typeConnect<<4, body)
}

func encodePublish(m Message, id uint16) []byte {
	header := byte(typePublish<<4) | (m.QoS&0x03)<<1
	if m.Retain {
		header |= 0x01
	}
	body := appendString(nil, m.Topic)
	if m.QoS > 0 {
		body = binary.BigEndian.AppendUint16(body, id)
	}
	return packet(header, append(body, m.Payload...))
}

func encodeSubscribe(id uint16, filters []string) []byte {
	body := binary.BigEndian.AppendUint16(nil, id)
	for _, f := range filters {
		body = appendString(body, f)
		body = append(body, 0) // QoS 0
	}
	return packet(typeSubscribe<<4|0x02, body)
}

// readPacket reads one control packet.
func readPacket(r *bufio.Reader) (typ, flags byte, body []byte, err error) {
	h, err := r.ReadByte()
	if err != nil {
		return 0, 0, nil, err
	}
	n, mult := 0, 1
	for i := 0; ; i++ {
		if i == 4 {
			return 0, 0, nil, errors.New("mqtt: malformed remaining length")
		}
		d, err := r.ReadByte()
		if err != nil {
			return 0, 0, nil, err
		}
		n += int(d&0x7F) * mult
		if d&0x80 == 0 {
			break
		}
		mult *= 128
	}
	if n > maxPacket {
		return 0, 0, nil, fmt.Errorf("mqtt: %d byte packet is too large", n)
	}
	body = make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, 0, nil, err
	}
	return h >> 4, h & 0x0F, body, nil
}

func decodePublish(flags byte, body []byte) (Message, uint16, error) {
	m := Message{QoS: (flags >> 1) & 0x03, Retain: flags&0x01 != 0}
	if len(body) < 2 {
		return m, 0, errors.New("mqtt: short PUBLISH")
	}
	tl := int(binary.BigEndian.Uint16(body))
	if len(body) < 2+tl {
		return m, 0, errors.New("mqtt: short PUBLISH topic")
	}
	m.Topic = string(body[2 : 2+tl])
	rest := body[2+tl:]
	var id uint16
	if m.QoS > 0 {
		if len(rest) < 2 {
			return m, 0, errors.New("mqtt: PUBLISH without packet id")
		}
		id = binary.BigEndian.Uint16(rest)
		rest = rest[2:]
	}
	m.Payload = append([]byte(nil), rest...)
	return m, id, nil
}
