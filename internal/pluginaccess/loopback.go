package pluginaccess

import (
	"context"
	"net"
	"time"
)

const (
	maxPackets = 2048
	maxBytes   = 4 << 20
)

type budget struct {
	reset          time.Time
	packets, bytes int
}

func (b *budget) allow(now time.Time, n int) bool {
	if !now.Before(b.reset) {
		*b = budget{reset: now.Add(time.Second)}
	}
	if n <= 0 || b.packets >= maxPackets || n > maxBytes-b.bytes {
		return false
	}
	b.packets++
	b.bytes += n
	return true
}

// Listen opens only the approved local endpoint. A slow transport drops
// packets rather than blocking other plugins or accumulating frame history.
func (s *Session) Listen() (<-chan []byte, error) {
	r := s.request
	if r.Mode != Restricted || r.LoopbackUDP == 0 || s.Err() != nil {
		return nil, ErrNotAuthorized
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(r.LoopbackUDP)})
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(s.ctx, func() { conn.Close() })
	out := make(chan []byte, 1)
	go func() {
		defer close(out)
		defer conn.Close()
		defer stop()
		var limit budget
		buffer := make([]byte, 65535)
		for {
			n, from, err := conn.ReadFromUDPAddrPort(buffer)
			if err != nil || s.Err() != nil {
				return
			}
			if !from.Addr().IsLoopback() || !limit.allow(time.Now(), n) {
				continue
			}
			if len(out) == cap(out) {
				continue
			}
			select {
			case <-s.Done():
				return
			case out <- append([]byte(nil), buffer[:n]...):
			}
		}
	}()
	return out, nil
}
