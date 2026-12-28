package pluginruntime

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/Microsoft/go-winio"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
)

// Loopback is the host's receive-only UDP stream for a restricted driver.
type Loopback struct {
	conn net.Conn
	mu   sync.Mutex
}

func openRelay() (pluginapi.DatagramInput, error) {
	return OpenLoopback(context.Background())
}

// ReadFrom receives one complete packet without disclosing sender metadata.
func (l *Loopback) ReadFrom(dst []byte) (int, net.Addr, error) {
	data, err := l.Receive(context.Background())
	if err != nil {
		return 0, nil, err
	}
	if len(data) > len(dst) {
		return 0, nil, io.ErrShortBuffer
	}
	return copy(dst, data), nil, nil
}

// OpenLoopback negotiates the UDP extension before Main starts the v1
// handshake. Call Receive from Driver.Run and close the stream on shutdown.
func OpenLoopback(ctx context.Context) (*Loopback, error) {
	pipe, token := os.Getenv("VRCFT_UDP_PIPE"), os.Getenv(SessionTokenEnv)
	if pipe == "" || token == "" {
		return nil, ErrConnectionUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := winio.DialPipeContext(ctx, pipe)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	_, err = conn.Write([]byte("VRCFT-UDP/1 " + token))
	var ack [4]byte
	if err == nil {
		_, err = io.ReadFull(conn, ack[:])
	}
	if !stop() || err != nil || string(ack[:]) != "OK/1" {
		conn.Close()
		return nil, errors.New("pluginruntime: UDP negotiation failed")
	}
	return &Loopback{conn: conn}, nil
}

func (l *Loopback) Close() error { return l.conn.Close() }

// Receive returns one complete packet. Cancellation closes the stream to
// avoid resuming from a partially consumed frame.
func (l *Loopback) Receive(ctx context.Context) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer stop()
	var size [2]byte
	_, err := io.ReadFull(l.conn, size[:])
	if err == nil {
		data := make([]byte, binary.LittleEndian.Uint16(size[:]))
		if _, err = io.ReadFull(l.conn, data); err == nil {
			return data, nil
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, err
}
