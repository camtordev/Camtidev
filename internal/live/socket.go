package live

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
)

// maxMessage is the biggest message that the browser can send; a capture is a few megabytes.
const maxMessage = 64 << 20

// socket is the part of a WebSocket client (RFC 6455) that a local browser needs.
type socket struct {
	conn net.Conn
	r    *bufio.Reader
	mu   sync.Mutex
}

func dial(ctx context.Context, raw string) (*socket, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("live: address of the browser: %w", err)
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, fmt.Errorf("live: connect to the browser: %w", err)
	}
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	_, err = fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", u.RequestURI(), u.Host,
		base64.StdEncoding.EncodeToString(key))
	s := &socket{conn: conn, r: bufio.NewReaderSize(conn, 1<<16)}
	if err == nil {
		var res *http.Response
		if res, err = http.ReadResponse(s.r, nil); err == nil && res.StatusCode != http.StatusSwitchingProtocols {
			err = errors.New(res.Status)
		}
	}
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("live: talk to the browser: %w", err)
	}
	return s, nil
}

func (s *socket) write(op byte, data []byte) error {
	head := []byte{0x80 | op}
	switch n := len(data); {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n < 1<<16:
		head = binary.BigEndian.AppendUint16(append(head, 0x80|126), uint16(n))
	default:
		head = binary.BigEndian.AppendUint64(append(head, 0x80|127), uint64(n))
	}
	mask := make([]byte, 4)
	_, _ = rand.Read(mask)
	out := append(append([]byte{}, head...), mask...)
	for i, c := range data {
		out = append(out, c^mask[i%4])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.conn.Write(out)
	return err
}

// read returns the next message, joining its parts and answering the pings.
func (s *socket) read() ([]byte, error) {
	var out []byte
	for {
		h, part, err := s.frame(uint64(len(out)))
		if err != nil {
			return nil, err
		}
		switch h & 0x0f {
		case 8:
			return nil, io.EOF
		case 9:
			if err := s.write(10, part); err != nil {
				return nil, err
			}
			continue
		case 10:
			continue
		}
		out = append(out, part...)
		if h&0x80 != 0 {
			return out, nil
		}
	}
}

// frame reads one part of a message: its first byte and its data. have is what is already read of the message, which
// also counts for the limit of its size.
func (s *socket) frame(have uint64) (byte, []byte, error) {
	h := make([]byte, 2)
	if _, err := io.ReadFull(s.r, h); err != nil {
		return 0, nil, err
	}
	n := uint64(h[1] & 0x7f)
	if n >= 126 {
		ext := make([]byte, map[uint64]int{126: 2, 127: 8}[n])
		if _, err := io.ReadFull(s.r, ext); err != nil {
			return 0, nil, err
		}
		n = 0
		for _, c := range ext {
			n = n<<8 | uint64(c)
		}
	}
	if n+have > maxMessage {
		return 0, nil, errors.New("live: the browser sent a message that is too big")
	}
	part := make([]byte, n)
	if _, err := io.ReadFull(s.r, part); err != nil {
		return 0, nil, err
	}
	return h[0], part, nil
}
