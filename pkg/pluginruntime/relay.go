package pluginruntime

import (
	"os"

	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
)

// MainWithLoopback negotiates the relay before the control handshake when
// supplied by the host. A failed negotiation never falls back to native I/O.
func MainWithLoopback(driver pluginapi.LoopbackDriver) error {
	if os.Getenv("VRCFT_UDP_PIPE") != "" {
		stream, err := openRelay()
		if err != nil {
			return err
		}
		defer stream.Close()
		driver.UseRelay(stream)
	}
	return Main(driver)
}
