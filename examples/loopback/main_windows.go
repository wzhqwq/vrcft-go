// Loopback Eye receives a single unsigned byte per sample over the host relay.
package main

import (
	"context"
	"encoding/json"
	"os"
	"sync/atomic"

	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/pluginruntime"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

type driver struct{ input *pluginruntime.Loopback }

func (driver) Descriptor() pluginapi.Descriptor {
	return pluginapi.Descriptor{APIVersion: pluginapi.APIVersion, ID: "example.loopback", Name: "Loopback Eye", Version: "1.0.0", Description: "One byte controls left eye openness.", Capabilities: trackingmodel.CapabilityEye}
}

func (d driver) Run(ctx context.Context, host pluginapi.Host) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var invert atomic.Bool
	apply := func(config pluginapi.Config) {
		var settings struct {
			Invert bool `json:"invert"`
		}
		if len(config.Data) == 0 || json.Unmarshal(config.Data, &settings) == nil {
			invert.Store(settings.Invert)
		}
	}
	apply(host.Startup().Config)
	done := make(chan error, 1)
	go func() {
		var sequence uint64
		for {
			data, err := d.input.Receive(ctx)
			if err != nil {
				done <- err
				return
			}
			if len(data) != 1 {
				continue
			}
			sample := data[0]
			if invert.Load() {
				sample = 255 - sample
			}
			sequence++
			if sequence == 1 {
				host.PublishStatus(pluginapi.DeviceStatus{State: pluginapi.DeviceReady})
			}
			host.PublishFrame(trackingmodel.TrackingFrame{
				Sequence: sequence, Capabilities: trackingmodel.CapabilityEye,
				Eye: trackingmodel.EyeSample{Valid: trackingmodel.EyeValidLeftOpenness, LeftOpenness: float32(sample) / 255},
			})
		}
	}()
	for {
		select {
		case err := <-done:
			return err
		case ev, ok := <-host.Events():
			if change, ok := ev.(pluginapi.ConfigChanged); ok {
				apply(change.Config)
			}
			if _, stop := ev.(pluginapi.ShutdownRequested); !ok || stop {
				cancel()
				<-done
				return nil
			}
		case <-ctx.Done():
			<-done
			return ctx.Err()
		}
	}
}

func run() error {
	input, err := pluginruntime.OpenLoopback(context.Background())
	if err != nil {
		return err
	}
	defer input.Close()
	return pluginruntime.Main(driver{input})
}

func main() {
	if run() != nil {
		os.Exit(1)
	}
}
