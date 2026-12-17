// Package plugincontainment runs verified read-only copies of plugin packages.
package plugincontainment

import (
	"context"
	"errors"
	"net"
)

var ErrIsolation = errors.New("plugins: restricted launch unavailable")
var ErrRelay = errors.New("plugins: loopback UDP port unavailable")
var ErrNegotiation = errors.New("plugins: restricted transport negotiation failed")

type Config struct {
	PipeName, Token, Entrypoint string
	Stage                       func(string) error
	Packets                     <-chan []byte
}
type Session interface {
	PID() int
	Kill() error
	Wait() error
	Accept(context.Context) (net.Conn, error)
	Ready()
	Close()
}
