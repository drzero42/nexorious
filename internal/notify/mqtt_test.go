package notify

import (
	"bufio"
	"context"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// connAck is an MQTT 5 CONNACK packet that accepts the client.
var connAck = []byte{0x20, 3, 0, 0, 0}

// mqttBroker is a loopback broker that hands every connection to serve, and
// counts them. With tlsConfig set it speaks TLS.
func mqttBroker(t *testing.T, tlsConfig *tls.Config, serve func(net.Conn)) (addr string, conns *atomic.Int32) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	addr = l.Addr().String()
	if tlsConfig != nil {
		l = tls.NewListener(l, tlsConfig)
	}
	conns = new(atomic.Int32)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			conns.Add(1)
			go func() {
				defer conn.Close()
				serve(conn)
			}()
		}
	}()
	return addr, conns
}

// readMQTTPacket reads one packet and returns its type and its body.
func readMQTTPacket(r io.ByteReader) (kind byte, body []byte, err error) {
	first, err := r.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	size, err := binary.ReadUvarint(r)
	if err != nil {
		return 0, nil, err
	}
	for range size {
		b, err := r.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		body = append(body, b)
	}
	return first >> 4, body, nil
}

// acceptMessages accepts the client and hands on the body of each PUBLISH.
func acceptMessages(published chan<- string) func(net.Conn) {
	return func(conn net.Conn) {
		r := bufio.NewReader(conn)
		for {
			kind, body, err := readMQTTPacket(r)
			if err != nil {
				return
			}
			switch kind {
			case 1: // CONNECT
				if _, err := conn.Write(connAck); err != nil {
					return
				}
			case 3: // PUBLISH
				published <- string(body)
			}
		}
	}
}

// webSocketServer upgrades the connection and hands it to serve as the byte
// stream MQTT sees.
func webSocketServer(serve func(net.Conn)) func(net.Conn) {
	return func(conn net.Conn) {
		r := bufio.NewReader(conn)
		req, err := http.ReadRequest(r)
		if err != nil {
			return
		}
		sum := sha1.Sum([]byte(req.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
			"Sec-WebSocket-Protocol: mqtt\r\nSec-WebSocket-Accept: "+base64.StdEncoding.EncodeToString(sum[:])+"\r\n\r\n"); err != nil {
			return
		}
		serve(&webSocketConn{Conn: conn, r: r})
	}
}

// webSocketConn is the server's end of a WebSocket connection, as far as these
// tests need it: unfragmented frames, one binary frame per write.
type webSocketConn struct {
	net.Conn
	r       *bufio.Reader
	pending []byte
}

func (c *webSocketConn) Read(p []byte) (int, error) {
	for len(c.pending) == 0 {
		var head [2]byte
		if _, err := io.ReadFull(c.r, head[:]); err != nil {
			return 0, err
		}
		if head[0]&0xf == 8 { // close
			return 0, io.EOF
		}
		size := int(head[1] & 0x7f)
		if size == 126 {
			var long [2]byte
			if _, err := io.ReadFull(c.r, long[:]); err != nil {
				return 0, err
			}
			size = int(binary.BigEndian.Uint16(long[:]))
		}
		// A client masks every frame with four bytes.
		frame := make([]byte, 4+size)
		if _, err := io.ReadFull(c.r, frame); err != nil {
			return 0, err
		}
		c.pending = frame[4:]
		for i := range c.pending {
			c.pending[i] ^= frame[i%4]
		}
	}
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}

func (c *webSocketConn) Write(p []byte) (int, error) {
	frame := append([]byte{0x82, 127}, binary.BigEndian.AppendUint64(nil, uint64(len(p)))...)
	if len(p) < 126 {
		frame = []byte{0x82, byte(len(p))}
	} else if len(p) <= 0xffff {
		frame = append([]byte{0x82, 126}, binary.BigEndian.AppendUint16(nil, uint16(len(p)))...)
	}
	if _, err := c.Conn.Write(append(frame, p...)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// mqttTransports are the ways a channel URL can reach a broker.
var mqttTransports = []struct {
	name, scheme, query string
	tls, webSocket      bool
}{
	{name: "tcp", scheme: "mqtt"},
	{name: "tls", scheme: "mqtts", query: "?skiptlsverify=yes", tls: true},
	{name: "websocket", scheme: "mqtt", query: "?websocketpath=/mqtt", webSocket: true},
}

// eachMQTTTransport runs test for every transport, against a broker that treats
// its connections with serve. The channel URL holds the password "s3cretpass".
func eachMQTTTransport(t *testing.T, serve func(net.Conn), test func(t *testing.T, channelURL string, conns *atomic.Int32)) {
	for _, tr := range mqttTransports {
		t.Run(tr.name, func(t *testing.T) {
			handler := serve
			if tr.webSocket {
				handler = webSocketServer(serve)
			}
			var tlsConfig *tls.Config
			if tr.tls {
				srv := httptest.NewTLSServer(http.NotFoundHandler())
				srv.Close()
				tlsConfig = &tls.Config{Certificates: srv.TLS.Certificates}
			}
			addr, conns := mqttBroker(t, tlsConfig, handler)
			test(t, tr.scheme+"://user:s3cretpass@"+addr+"/some/topic"+tr.query, conns)
		})
	}
}

func TestShoutrrrSenderDeliversToMQTT(t *testing.T) {
	published := make(chan string, len(mqttTransports))
	eachMQTTTransport(t, acceptMessages(published), func(t *testing.T, channelURL string, _ *atomic.Int32) {
		t.Parallel()
		if err := NewShoutrrrSender(BlockNone).Send(context.Background(), channelURL, "T", "the message"); err != nil {
			t.Fatalf("send: %v", err)
		}
		select {
		case got := <-published:
			if !strings.Contains(got, "some/topic") || !strings.HasSuffix(got, "the message") {
				t.Errorf("broker got %q, want the message on some/topic", got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the broker got no message")
		}
	})
}

// promptly is how soon a send that cannot succeed has to end. The MQTT client
// would otherwise try again until the send's 30 seconds are over.
const promptly = 5 * time.Second

func TestShoutrrrSenderRefusesBlockedMQTTAddressPromptly(t *testing.T) {
	eachMQTTTransport(t, func(net.Conn) {}, func(t *testing.T, channelURL string, conns *atomic.Int32) {
		start := time.Now()
		err := NewShoutrrrSender(BlockLocal).Send(context.Background(), channelURL, "T", "B")
		if took := time.Since(start); took > promptly {
			t.Errorf("the refusal took %v", took)
		}
		assertBlocked(t, err, conns)
	})
}

// assertMQTTFailure fails unless err gives the reason and neither the broker's
// address nor the password.
func assertMQTTFailure(t *testing.T, err error, took time.Duration, reason string) {
	t.Helper()
	if err == nil {
		t.Fatal("the send succeeded")
	}
	if took > promptly {
		t.Errorf("the send took %v to fail", took)
	}
	if !strings.Contains(err.Error(), reason) {
		t.Errorf("error %q does not give the reason %q", err, reason)
	}
	for _, piece := range []string{"s3cretpass", "127.0.0.1"} {
		if strings.Contains(err.Error(), piece) {
			t.Errorf("error %q carries %q of the URL", err, piece)
		}
	}
}

func TestShoutrrrSenderReportsAnUnreachableMQTTBroker(t *testing.T) {
	for _, tr := range mqttTransports {
		t.Run(tr.name, func(t *testing.T) {
			channelURL := tr.scheme + "://user:s3cretpass@127.0.0.1:" + closedLocalPort(t) + "/some/topic" + tr.query
			start := time.Now()
			err := NewShoutrrrSender(BlockNone).Send(context.Background(), channelURL, "T", "B")
			assertMQTTFailure(t, err, time.Since(start), "connection refused")
		})
	}
}

// A connection that opens and then fails ends the send too, the first time.
func TestShoutrrrSenderEndsAtTheFirstFailedMQTTConnection(t *testing.T) {
	tests := []struct {
		name string
		// answers are what the broker sends after each packet it gets. After
		// the last it reads one packet more and hangs up.
		answers [][]byte
		reason  string
	}{
		{"hangs up on the client", nil, "closed the connection"},
		{"is unavailable", [][]byte{{0x20, 3, 0, 0x88, 0}}, "unavailable"},
		// Some brokers hang up on a message the user may not publish. At QoS 1
		// the client would connect and send it again.
		{"hangs up on the message", [][]byte{connAck}, "closed the connection"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serve := func(conn net.Conn) {
				r := bufio.NewReader(conn)
				for _, answer := range tt.answers {
					if _, _, err := readMQTTPacket(r); err != nil {
						return
					}
					if _, err := conn.Write(answer); err != nil {
						return
					}
				}
				_, _, _ = readMQTTPacket(r)
			}
			eachMQTTTransport(t, serve, func(t *testing.T, channelURL string, conns *atomic.Int32) {
				t.Parallel()
				sep := "?"
				if strings.Contains(channelURL, "?") {
					sep = "&"
				}
				start := time.Now()
				err := NewShoutrrrSender(BlockNone).Send(context.Background(), channelURL+sep+"qos=1", "T", "B")
				assertMQTTFailure(t, err, time.Since(start), tt.reason)
				if got := conns.Load(); got != 1 {
					t.Errorf("the send connected %d times, want once", got)
				}
			})
		})
	}
}

// The client connects again for good reasons as well: a broker may speak only
// MQTT 3.1.1, and may hold an old session of the channel's client ID, which the
// client has it discard. Such a send must not end early.
func TestShoutrrrSenderLetsMQTTConnectAgainWhenItMust(t *testing.T) {
	published := make(chan string, 1)
	var hasSession atomic.Bool
	hasSession.Store(true)
	addr, conns := mqttBroker(t, nil, func(conn net.Conn) {
		r := bufio.NewReader(conn)
		for {
			kind, body, err := readMQTTPacket(r)
			if err != nil {
				return
			}
			switch kind {
			case 1: // CONNECT: the protocol name "MQTT" with its length, the version, the flags
				if body[6] != 4 {
					_, _ = conn.Write([]byte{0x20, 2, 0, 1}) // unacceptable protocol version
					return
				}
				clean := body[7]&2 != 0
				var present byte
				if hasSession.Swap(!clean) && !clean {
					present = 1
				}
				_, err = conn.Write([]byte{0x20, 2, present, 0})
			case 3: // PUBLISH: the topic with its length, then the packet identifier
				id := 2 + int(binary.BigEndian.Uint16(body))
				published <- string(body[id+2:])
				_, err = conn.Write([]byte{0x40, 2, body[id], body[id+1]})
			case 14: // DISCONNECT
				return
			}
			if err != nil {
				return
			}
		}
	})
	if err := NewShoutrrrSender(BlockNone).Send(context.Background(), "mqtt://"+addr+"/topic?qos=1&clientid=nexorious", "T", "the message"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if got := <-published; got != "the message" {
		t.Errorf("broker got %q", got)
	}
	if got := conns.Load(); got < 4 {
		t.Errorf("broker got %d connections: the send never met the old session", got)
	}
}

// A packet header can claim 256 MiB. The client must not reserve that much
// before the bytes arrive, where the read cap cannot help (#1752).
func TestShoutrrrSenderReservesLittleForAHugeMQTTPacket(t *testing.T) {
	claimHuge := func(conn net.Conn) {
		r := bufio.NewReader(conn)
		if _, _, err := readMQTTPacket(r); err != nil {
			return
		}
		// A CONNACK of 268,435,455 bytes, of which none follows.
		if _, err := conn.Write([]byte{0x20, 0xff, 0xff, 0xff, 0x7f}); err != nil {
			return
		}
		_, _ = r.ReadByte() // until the client gives up
	}
	eachMQTTTransport(t, claimHuge, func(t *testing.T, channelURL string, conns *atomic.Int32) {
		sender := &ShoutrrrSender{policy: BlockNone, timeout: time.Second}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		err := sender.Send(context.Background(), channelURL, "T", "B")
		runtime.ReadMemStats(&after)
		if err == nil {
			t.Fatal("a send to a broker that never finishes its answer succeeded")
		}
		if conns.Load() == 0 {
			t.Fatal("the send never reached the broker")
		}
		// Loose: TotalAlloc counts everything the process allocated meanwhile.
		if got := after.TotalAlloc - before.TotalAlloc; got > 32<<20 {
			t.Errorf("the send allocated %d MiB", got>>20)
		}
	})
}
