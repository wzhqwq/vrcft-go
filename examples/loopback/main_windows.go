// Loopback Eye receives a single unsigned byte per sample over the host relay.
package main

import (
	"context"
	"os"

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
			sequence++
			if sequence == 1 {
				host.PublishStatus(pluginapi.DeviceStatus{State: pluginapi.DeviceReady})
			}
			host.PublishFrame(trackingmodel.TrackingFrame{
				Sequence: sequence, Capabilities: trackingmodel.CapabilityEye,
				Eye: trackingmodel.EyeSample{Valid: trackingmodel.EyeValidLeftOpenness, LeftOpenness: float32(data[0]) / 255},
			})
		}
	}()
	for {
		select {
		case err := <-done:
			return err
		case ev, ok := <-host.Events():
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
