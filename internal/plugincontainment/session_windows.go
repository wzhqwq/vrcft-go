package plugincontainment

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"io"
	"net"
	"path/filepath"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

type session struct {
	sandboxProcess
	control, relay net.Listener
	input          net.Conn
	config         Config
}

func restrictedEnvironment(data string) ([]string, error) {
	sys, err := windows.GetWindowsDirectory()
	if err != nil {
		return nil, err
	}
	return []string{
		"APPDATA=" + data, "LOCALAPPDATA=" + data, "SystemRoot=" + sys,
		"TEMP=" + data, "TMP=" + data, "USERPROFILE=" + data, "VRCFT_DATA_DIR=" + data,
	}, nil
}

func Launch(ctx context.Context, c Config) (Session, error) {
	if c.Stage == nil || !filepath.IsLocal(c.Entrypoint) || c.PipeName == "" || c.Token == "" {
		return nil, ErrIsolation
	}
	s := &session{config: c}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	acl, err := s.prepare()
	if err != nil {
		return nil, err
	}
	pkg := filepath.Join(s.root, "readonly", "package")
	if err = c.Stage(pkg); err != nil {
		return nil, err
	}
	pipe := `\\.\pipe\vrcft-` + c.PipeName
	cfg := &winio.PipeConfig{SecurityDescriptor: acl, InputBufferSize: 65536, OutputBufferSize: 65536}
	s.control, err = winio.ListenPipe(pipe, cfg)
	if err != nil {
		return nil, err
	}
	data := filepath.Join(s.root, "data")
	env, err := restrictedEnvironment(data)
	if err != nil {
		return nil, err
	}
	env = append(env, "VRCFT_PIPE_NAME="+c.PipeName, "VRCFT_SESSION_TOKEN="+c.Token)
	if c.Packets != nil {
		s.relay, err = winio.ListenPipe(pipe+"-udp", cfg)
		if err != nil {
			return nil, err
		}
		env = append(env, "VRCFT_UDP_PIPE="+pipe+"-udp")
	}
	if err = s.start(ctx, pkg, c.Entrypoint, env); err != nil {
		return nil, err
	}
	ok = true
	return s, nil
}

func (s *session) accept(ctx context.Context, l net.Listener) (net.Conn, error) {
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer stop()
	conn, err := l.Accept()
	if err != nil {
		return nil, err
	}
	var peer uint32
	fd, ok := conn.(interface{ Fd() uintptr })
	if !ok || windows.GetNamedPipeClientProcessId(windows.Handle(fd.Fd()), &peer) != nil || peer != s.proc.ProcessId {
		conn.Close()
		return nil, ErrNegotiation
	}
	return conn, nil
}

// Both channels must belong to the process created in this job. No datagram
// is sent until the regular authenticated plugin handshake reaches Ready.
func (s *session) Accept(ctx context.Context) (net.Conn, error) {
	if s.relay != nil {
		conn, err := s.accept(ctx, s.relay)
		if err != nil {
			return nil, err
		}
		s.input = conn
		deadline, ok := ctx.Deadline()
		if !ok {
			return nil, ErrNegotiation
		}
		if err = conn.SetDeadline(deadline); err != nil {
			return nil, err
		}
		stop := context.AfterFunc(ctx, func() { conn.Close() })
		expected := []byte("VRCFT-UDP/1 " + s.config.Token)
		hello := make([]byte, len(expected))
		_, err = io.ReadFull(conn, hello)
		if err == nil && subtle.ConstantTimeCompare(hello, expected) == 1 {
			_, err = conn.Write([]byte("OK/1"))
		} else {
			err = ErrNegotiation
		}
		if !stop() || err != nil {
			return nil, ErrNegotiation
		}
		if err = conn.SetDeadline(time.Time{}); err != nil {
			return nil, err
		}
	}
	return s.accept(ctx, s.control)
}

func (s *session) Ready() {
	if s.input == nil {
		return
	}
	go func() {
		// Stop forwarding on cancellation, but keep the pipe open until
		// the control channel has delivered ShutdownRequested. An early
		// EOF would race the driver's normal shutdown.
		for data := range s.config.Packets {
			var size [2]byte
			binary.LittleEndian.PutUint16(size[:], uint16(len(data)))
			err := s.input.SetWriteDeadline(time.Now().Add(2 * time.Second))
			if err == nil {
				_, err = s.input.Write(size[:])
			}
			if err == nil {
				_, err = s.input.Write(data)
			}
			if err != nil {
				_ = s.input.Close()
				return
			}
		}
	}()
}

func (s *session) Close() {
	if s.input != nil {
		s.input.Close()
	}
	if s.relay != nil {
		s.relay.Close()
	}
	if s.control != nil {
		s.control.Close()
	}
	s.cleanup()
}
