//go:build !windows

package pluginruntime

import "github.com/wzhqwq/vrcft-go/pkg/pluginapi"

func openRelay() (pluginapi.DatagramInput, error) { return nil, ErrConnectionUnavailable }
