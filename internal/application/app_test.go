package application

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/avatar"
	"github.com/wzhqwq/vrcft-go/internal/osc"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
	"github.com/wzhqwq/vrcft-go/internal/processing"
	"github.com/wzhqwq/vrcft-go/internal/tracking"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

func TestValidateConfigChecksWithoutConstructingApplication(t *testing.T) {
	valid := validApplicationConfig(t)
	if err := ValidateConfig(valid); err != nil {
		t.Fatalf("ValidateConfig(valid) error = %v", err)
	}

	invalid := valid
	invalid.FrameInterval = -time.Nanosecond
	if err := ValidateConfig(invalid); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("ValidateConfig(invalid) error = %v, want errors.Is(_, %v)", err, ErrInvalidConfig)
	}
}

func TestApplicationUpdateProcessingSwapsRunningPipeline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	coordinator := &coordinator{pipeline: &fakeFramePipeline{}, pipelineCommands: make(chan pipelineCommand), runDone: done}
	go func() {
		defer close(done)
		coordinator.run(ctx, coordinatorInputs{}, nil)
	}()
	app := &Application{lifecycle: applicationRunning, coordinator: &coordinatorRunner{coordinator: coordinator}}
	if err := app.UpdateProcessing(ctx, processing.DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	if _, ok := coordinator.pipeline.(*processing.Pipeline); !ok {
		t.Fatalf("active pipeline = %T, want *processing.Pipeline", coordinator.pipeline)
	}
	cancel()
	<-done
}

func TestApplicationPreviewConsumerCanStartUpdateAndStop(t *testing.T) {
	harness := newCoordinatorHarness(t)
	app := &Application{lifecycle: applicationRunning, coordinator: &coordinatorRunner{coordinator: harness.coordinator}}
	description := ConsumerDescription{Channels: []processing.ChannelID{processing.ChannelEyeLeftOpenness}}
	id, samples, err := app.StartProcessingPreview(context.Background(), description, nil)
	if err != nil || id == 0 || samples == nil {
		t.Fatalf("start preview = (%d, %v, %v)", id, samples, err)
	}
	draft := processing.DefaultConfig()
	draft.DefaultChannel.Tuning.Gain = 2
	if err := app.UpdateProcessingPreview(context.Background(), id, draft); err != nil {
		t.Fatal(err)
	}
	if err := app.StopProcessingPreview(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	select {
	case _, ok := <-samples:
		if ok {
			t.Fatal("stopped preview stream remained open")
		}
	default:
		t.Fatal("stopped preview stream was not closed")
	}
}

func TestApplicationConstructsComponentsInDependencyOrder(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)

	app, err := newApplication(validApplicationConfig(t), harness.dependencies())
	if err != nil {
		t.Fatalf("newApplication() error = %v", err)
	}
	if app == nil {
		t.Fatal("newApplication() = nil")
	}

	want := []string{
		"construct.tracking",
		"construct.frame-sink",
		"construct.plugins",
		"construct.processing",
		"construct.avatar",
		"construct.osc.external",
		"construct.installer",
		"construct.coordinator",
	}
	if got := harness.trace.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("construction trace = %v, want %v", got, want)
	}
	if got := harness.lifecycleCalls(); got != 0 {
		t.Fatalf("construction lifecycle calls = %d, want zero", got)
	}
}

func TestApplicationConstructionFailureStopsWithoutLifecycleSideEffects(t *testing.T) {
	tests := []struct {
		factory string
		owner   string
	}{
		{factory: "tracking", owner: "tracking service"},
		{factory: "frame-sink", owner: "plugin frame sink"},
		{factory: "plugins", owner: "plugin manager"},
		{factory: "processing", owner: "processing pipeline"},
		{factory: "avatar", owner: "avatar planner"},
		{factory: "osc", owner: "OSC service"},
		{factory: "installer", owner: "plan installer"},
		{factory: "coordinator", owner: "coordinator"},
	}

	for _, test := range tests {
		t.Run(test.factory, func(t *testing.T) {
			wantErr := fmt.Errorf("%s unavailable", test.factory)
			harness := newApplicationHarness(t, test.factory, wantErr)

			app, err := newApplication(validApplicationConfig(t), harness.dependencies())
			if app != nil {
				t.Fatalf("newApplication() app = %#v, want nil", app)
			}
			if !errors.Is(err, wantErr) {
				t.Fatalf("newApplication() error = %v, want errors.Is(_, %v)", err, wantErr)
			}
			if !strings.Contains(err.Error(), test.owner) {
				t.Fatalf("newApplication() error = %q, want owner %q", err, test.owner)
			}
			if got := harness.lifecycleCalls(); got != 0 {
				t.Fatalf("construction failure lifecycle calls = %d, want zero", got)
			}
		})
	}
}

func TestApplicationProductionConstructionOwnsCompleteBackend(t *testing.T) {
	app, err := NewApp(validApplicationConfig(t))
	if err != nil {
		t.Fatalf("NewApp() error = %v", err)
	}
	if app == nil {
		t.Fatal("NewApp() = nil")
	}

	if err := app.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

func TestApplicationStartSubscribesBeforeProducersAndStartsOSCLast(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	wantSnapshots := []plugins.RuntimeSnapshot{
		{ID: "eye", Name: "Eye Tracker", Capabilities: trackingmodel.CapabilityEye, Enabled: true, Active: true, State: plugins.StateRunning, PID: 101},
		{ID: "face", Name: "Face Tracker", Capabilities: trackingmodel.CapabilityExpression, Enabled: true, Active: false, State: plugins.StateStopped},
	}
	harness.manager.snapshots = append([]plugins.RuntimeSnapshot(nil), wantSnapshots...)
	app := harness.newApp(t)

	if err := app.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	want := []string{
		"subscribe.avatar",
		"subscribe.osc",
		"subscribe.plugins",
		"subscribe.merged",
		"plugins.start",
		"coordinator.start",
		"coordinator.ready",
		"plugins.list",
		"coordinator.reconcile",
		"osc.start",
	}
	if got := harness.trace.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("start trace = %v, want %v", got, want)
	}
	if status := app.Status(); status.Lifecycle != LifecycleRunning {
		t.Fatalf("Status().Lifecycle = %q, want %q", status.Lifecycle, LifecycleRunning)
	}
	if got := harness.coordinator.reconciledSnapshots(); !reflect.DeepEqual(got, wantSnapshots) {
		t.Fatalf("coordinator reconciled snapshots = %#v, want %#v", got, wantSnapshots)
	}
}

func TestApplicationStartSnapshotsOSCStatusBeforeFirstCoordinatorEvent(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	wantOSC := osc.OSCStatus{
		Running:   true,
		Connected: true,
		HasTarget: true,
		Target:    osc.OSCTarget{Host: "127.0.0.1", Port: 9000},
	}
	harness.osc.startedStatus = wantOSC
	app := harness.newApp(t)
	harness.osc.onStatus = func() {
		if !app.mu.TryLock() {
			t.Error("OSC Status called while Application lifecycle lock was held")
			return
		}
		app.mu.Unlock()
	}

	if err := app.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	status := app.Status()
	if status.Lifecycle != LifecycleRunning || status.OSC != wantOSC {
		t.Fatalf("post-Start status = %+v, want running with OSC %+v", status, wantOSC)
	}
}

func TestApplicationStartRollbackSnapshotsLatestOSCStatus(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	harness.osc.startErr = errors.New("OSC start failed")
	wantOSC := osc.OSCStatus{Running: false, LastError: "partial OSC startup failed"}
	harness.osc.startedStatus = wantOSC
	app := harness.newApp(t)

	if err := app.Start(context.Background()); !errors.Is(err, harness.osc.startErr) {
		t.Fatalf("Start() error = %v, want OSC start failure", err)
	}
	status := app.Status()
	if status.Lifecycle != LifecycleDegraded || status.OSC != wantOSC {
		t.Fatalf("rollback status = %+v, want degraded with OSC %+v", status, wantOSC)
	}
}

func TestApplicationCloseSnapshotsOSCStatusAfterShutdown(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	harness.osc.startedStatus = osc.OSCStatus{Running: true, Connected: true}
	wantClosedOSC := osc.OSCStatus{Running: false, Connected: false, LastError: "OSC closed"}
	harness.osc.closedStatus = wantClosedOSC
	app := harness.newApp(t)
	if err := app.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	if err := app.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	status := app.Status()
	if status.Lifecycle != LifecycleClosed || status.OSC != wantClosedOSC {
		t.Fatalf("post-Close status = %+v, want closed with OSC %+v", status, wantClosedOSC)
	}
}

func TestApplicationCloseWaitsForStartLifecycleOwnershipBeforeTeardown(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	harness.osc.startEntered = make(chan struct{})
	harness.osc.releaseStart = make(chan struct{})
	harness.osc.closeCalled = make(chan struct{}, 1)
	app := harness.newApp(t)

	startResult := make(chan error, 1)
	go func() { startResult <- app.Start(context.Background()) }()
	receiveApplicationSignal(t, harness.osc.startEntered, "OSC Start entry")

	closeCtx, cancelClose := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelClose()
	if err := app.Close(closeCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close() while Start owns lifecycle error = %v, want context deadline exceeded", err)
	}
	select {
	case <-harness.osc.closeCalled:
		close(harness.osc.releaseStart)
		<-startResult
		t.Fatal("Close() called OSC Close before blocked Start released lifecycle ownership")
	case <-time.After(20 * time.Millisecond):
	}

	close(harness.osc.releaseStart)
	if err := receiveApplicationError(t, startResult, "Start completion"); !errors.Is(err, ErrInvalidLifecycle) {
		t.Fatalf("Start() overtaken by Close error = %v, want errors.Is(_, ErrInvalidLifecycle)", err)
	}
	harness.trace.reset()
	if err := app.Close(context.Background()); err != nil {
		t.Fatalf("retry Close() error = %v", err)
	}
	want := []string{"osc.close", "coordinator.cancel", "coordinator.join", "plugins.close"}
	if got := harness.trace.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("serialized close trace = %v, want %v", got, want)
	}
}

func TestApplicationLifecycleDoesNotRegressWhenCloseOvertakesStart(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	harness.osc.startEntered = make(chan struct{})
	harness.osc.releaseStart = make(chan struct{})
	app := harness.newApp(t)
	updatesCtx, cancelUpdates := context.WithCancel(context.Background())
	defer cancelUpdates()
	updates := app.SubscribeStatus(updatesCtx)
	_ = receiveApplicationStatus(t, updates)

	startResult := make(chan error, 1)
	go func() { startResult <- app.Start(context.Background()) }()
	receiveApplicationSignal(t, harness.osc.startEntered, "OSC Start entry")
	if status := awaitApplicationLifecycle(t, updates, LifecycleStarting); status.Lifecycle != LifecycleStarting {
		t.Fatalf("startup lifecycle = %q, want starting", status.Lifecycle)
	}

	closeCtx, cancelClose := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelClose()
	if err := app.Close(closeCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close() while Start owns lifecycle error = %v, want context deadline exceeded", err)
	}
	if status := app.Status(); status.Lifecycle != LifecycleClosing {
		t.Fatalf("lifecycle after bounded Close = %q, want closing", status.Lifecycle)
	}

	close(harness.osc.releaseStart)
	_ = receiveApplicationError(t, startResult, "Start completion")
	if status := app.Status(); status.Lifecycle != LifecycleClosing {
		t.Fatalf("lifecycle after overtaken Start returns = %q, want closing", status.Lifecycle)
	}
	if err := app.Close(context.Background()); err != nil {
		t.Fatalf("final Close() error = %v", err)
	}
	if status := app.Status(); status.Lifecycle != LifecycleClosed {
		t.Fatalf("final lifecycle = %q, want closed", status.Lifecycle)
	}
}

func TestApplicationOSCStartFailureRollsBackCoordinatorThenPluginsAndJoinsErrors(t *testing.T) {
	oscStartErr := errors.New("OSC start failed")
	joinErr := errors.New("coordinator join failed")
	pluginCloseErr := errors.New("plugin close failed")
	harness := newApplicationHarness(t, "", nil)
	harness.osc.startErr = oscStartErr
	harness.coordinator.joinErr = joinErr
	harness.manager.closeErr = pluginCloseErr
	app := harness.newApp(t)

	err := app.Start(context.Background())
	for _, want := range []error{oscStartErr, joinErr, pluginCloseErr} {
		if !errors.Is(err, want) {
			t.Fatalf("Start() error = %v, want errors.Is(_, %v)", err, want)
		}
	}
	wantTail := []string{
		"osc.start",
		"coordinator.cancel",
		"coordinator.join",
		"plugins.close",
	}
	trace := harness.trace.snapshot()
	if len(trace) < len(wantTail) || !reflect.DeepEqual(trace[len(trace)-len(wantTail):], wantTail) {
		t.Fatalf("rollback trace = %v, want tail %v", trace, wantTail)
	}
}

func TestApplicationCloseRetriesStartupCleanupThatDidNotComplete(t *testing.T) {
	startErr := errors.New("OSC start failed")
	joinErr := errors.New("first coordinator join failed")
	managerCloseErr := errors.New("first manager close failed")
	startCtx, cancelStart := context.WithCancel(context.Background())
	harness := newApplicationHarness(t, "", nil)
	harness.osc.startErr = startErr
	harness.osc.onStart = cancelStart
	harness.coordinator.joinErrs = []error{joinErr, nil}
	harness.manager.closeErrs = []error{managerCloseErr, nil}
	app := harness.newApp(t)

	err := app.Start(startCtx)
	for _, want := range []error{startErr, joinErr, managerCloseErr} {
		if !errors.Is(err, want) {
			t.Fatalf("Start() error = %v, want errors.Is(_, %v)", err, want)
		}
	}
	if got := harness.coordinator.joinContextErrors(); len(got) != 1 || got[0] != nil {
		t.Fatalf("startup coordinator join context errors = %v, want [nil]", got)
	}
	if got := harness.manager.closeContextErrors(); len(got) != 1 || got[0] != nil {
		t.Fatalf("startup Manager close context errors = %v, want [nil]", got)
	}
	receiveApplicationSignal(t, harness.coordinator.cancelledSignal(), "coordinator rollback cancellation")

	harness.trace.reset()
	if err := app.Close(context.Background()); err != nil {
		t.Fatalf("Close() retry error = %v", err)
	}
	want := []string{"osc.close", "coordinator.join", "plugins.close"}
	if got := harness.trace.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup retry trace = %v, want %v", got, want)
	}
}

func TestApplicationManagerStartFailureStartsNoOwnedComponent(t *testing.T) {
	wantErr := errors.New("manager start failed")
	harness := newApplicationHarness(t, "", nil)
	harness.manager.startErr = wantErr
	app := harness.newApp(t)

	err := app.Start(context.Background())
	if !errors.Is(err, wantErr) {
		t.Fatalf("Start() error = %v, want errors.Is(_, %v)", err, wantErr)
	}
	want := []string{
		"subscribe.avatar",
		"subscribe.osc",
		"subscribe.plugins",
		"subscribe.merged",
		"plugins.start",
	}
	if got := harness.trace.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("start failure trace = %v, want %v", got, want)
	}
}

func TestApplicationCoordinatorStartFailureClosesStartedManagerOnly(t *testing.T) {
	startErr := errors.New("coordinator start failed")
	pluginCloseErr := errors.New("plugin close failed")
	harness := newApplicationHarness(t, "", nil)
	harness.coordinator.startErr = startErr
	harness.manager.closeErr = pluginCloseErr
	app := harness.newApp(t)

	err := app.Start(context.Background())
	for _, want := range []error{startErr, pluginCloseErr} {
		if !errors.Is(err, want) {
			t.Fatalf("Start() error = %v, want errors.Is(_, %v)", err, want)
		}
	}
	wantTail := []string{"plugins.start", "coordinator.start", "plugins.close"}
	trace := harness.trace.snapshot()
	if len(trace) < len(wantTail) || !reflect.DeepEqual(trace[len(trace)-len(wantTail):], wantTail) {
		t.Fatalf("rollback trace = %v, want tail %v", trace, wantTail)
	}
}

func TestApplicationCloseIsReverseOrderedStableAndRejectsRestart(t *testing.T) {
	oscCloseErr := errors.New("OSC close failed")
	joinErr := errors.New("coordinator join failed")
	pluginCloseErr := errors.New("plugin close failed")
	harness := newApplicationHarness(t, "", nil)
	harness.osc.closeErr = oscCloseErr
	harness.coordinator.joinErr = joinErr
	harness.manager.closeErr = pluginCloseErr
	app := harness.newApp(t)
	if err := app.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	harness.trace.reset()

	first := app.Close(context.Background())
	for _, want := range []error{oscCloseErr, joinErr, pluginCloseErr} {
		if !errors.Is(first, want) {
			t.Fatalf("Close() error = %v, want errors.Is(_, %v)", first, want)
		}
	}
	want := []string{"osc.close", "coordinator.cancel", "coordinator.join", "plugins.close"}
	if got := harness.trace.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("close trace = %v, want %v", got, want)
	}

	second := app.Close(context.Background())
	if second != first {
		t.Fatalf("second Close() error = %v, want cached %v", second, first)
	}
	if got := harness.trace.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("repeated close trace = %v, want unchanged %v", got, want)
	}
	if err := app.Start(context.Background()); !errors.Is(err, ErrInvalidLifecycle) {
		t.Fatalf("Start() after Close error = %v, want errors.Is(_, ErrInvalidLifecycle)", err)
	}
	if status := app.Status(); status.Lifecycle != LifecycleClosed {
		t.Fatalf("Status().Lifecycle = %q, want %q", status.Lifecycle, LifecycleClosed)
	}
}

func TestApplicationCloseBeforeStartClosesConstructedBoundaries(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	app := harness.newApp(t)

	if err := app.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	want := []string{"osc.close", "plugins.close"}
	if got := harness.trace.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("close-before-start trace = %v, want %v", got, want)
	}
	if err := app.Start(context.Background()); !errors.Is(err, ErrInvalidLifecycle) {
		t.Fatalf("Start() after Close error = %v, want errors.Is(_, ErrInvalidLifecycle)", err)
	}
}

func TestApplicationStatusAccessorsExposeOwnedLifecycleSnapshots(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	app := harness.newApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	updates := app.SubscribeStatus(ctx)

	created := receiveApplicationStatus(t, updates)
	if created.Lifecycle != LifecycleCreated {
		t.Fatalf("initial lifecycle = %q, want %q", created.Lifecycle, LifecycleCreated)
	}
	created.PluginFailures = append(created.PluginFailures, PluginControlFailure{PluginID: "caller-owned"})
	if got := app.Status().PluginFailures; len(got) != 0 {
		t.Fatalf("Status().PluginFailures = %v, want owned empty slice", got)
	}

	if err := app.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	running := awaitApplicationLifecycle(t, updates, LifecycleRunning)
	if running.Revision <= created.Revision {
		t.Fatalf("running revision = %d, want greater than created revision %d", running.Revision, created.Revision)
	}
	if err := app.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	closed := awaitApplicationLifecycle(t, updates, LifecycleClosed)
	if closed.Revision <= running.Revision {
		t.Fatalf("closed revision = %d, want greater than running revision %d", closed.Revision, running.Revision)
	}

	cancel()
	select {
	case _, ok := <-updates:
		if ok {
			t.Fatal("SubscribeStatus() delivered a value after cancellation, want closed channel")
		}
	case <-time.After(time.Second):
		t.Fatal("SubscribeStatus() did not close after cancellation")
	}
}

func TestApplicationPluginMutationsRequireRunningLifecycle(t *testing.T) {
	for _, lifecycle := range []applicationLifecycle{
		applicationCreated,
		applicationStarting,
		applicationFailed,
		applicationClosing,
		applicationClosed,
	} {
		t.Run(fmt.Sprintf("state-%d", lifecycle), func(t *testing.T) {
			harness := newApplicationHarness(t, "", nil)
			app := harness.newApp(t)
			app.mu.Lock()
			app.lifecycle = lifecycle
			app.mu.Unlock()

			for _, mutate := range []struct {
				name string
				call func() error
			}{
				{name: "enable", call: func() error {
					return app.SetPluginEnabled(context.Background(), "vendor.alpha", true)
				}},
				{name: "disable", call: func() error {
					return app.SetPluginEnabled(context.Background(), "vendor.alpha", false)
				}},
				{name: "update", call: func() error {
					return app.UpdatePluginConfig(context.Background(), "vendor.alpha", pluginapi.Config{Revision: 1, Data: []byte(`{"gain":2}`)})
				}},
			} {
				t.Run(mutate.name, func(t *testing.T) {
					if err := mutate.call(); !errors.Is(err, ErrInvalidLifecycle) {
						t.Fatalf("mutation error = %v, want errors.Is(_, ErrInvalidLifecycle)", err)
					}
					if got := harness.manager.pluginCalls(); len(got) != 0 {
						t.Fatalf("manager calls = %v, want none", got)
					}
				})
			}
		})
	}
}

func TestApplicationPluginMutationsDelegateOnceWhileRunning(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	app := harness.newApp(t)
	app.mu.Lock()
	app.lifecycle = applicationRunning
	app.mu.Unlock()
	harness.manager.onPluginCall = func() {
		if !app.mu.TryLock() {
			t.Error("plugin Manager called while Application lifecycle lock was held")
			return
		}
		app.mu.Unlock()
	}

	config := pluginapi.Config{Revision: 2, Data: []byte(`{"gain":2}`)}
	if err := app.SetPluginEnabled(context.Background(), "vendor.alpha", true); err != nil {
		t.Fatalf("SetPluginEnabled(enable) error = %v", err)
	}
	if err := app.SetPluginEnabled(context.Background(), "vendor.alpha", false); err != nil {
		t.Fatalf("SetPluginEnabled(disable) error = %v", err)
	}
	if err := app.UpdatePluginConfig(context.Background(), "vendor.alpha", config); err != nil {
		t.Fatalf("UpdatePluginConfig() error = %v", err)
	}
	config.Data[2] = 'X'

	want := []fakeApplicationPluginCall{
		{operation: "enable", id: "vendor.alpha"},
		{operation: "disable", id: "vendor.alpha"},
		{operation: "update", id: "vendor.alpha", config: pluginapi.Config{Revision: 2, Data: []byte(`{"gain":2}`)}},
	}
	if got := harness.manager.pluginCalls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("manager calls = %#v, want %#v", got, want)
	}
}

func TestApplicationPluginMutationsRejectNilContextAndWrapManagerErrors(t *testing.T) {
	managerErr := errors.New("plugin operation failed")
	harness := newApplicationHarness(t, "", nil)
	harness.manager.enableErr = managerErr
	harness.manager.disableErr = managerErr
	harness.manager.updateErr = managerErr
	app := harness.newApp(t)
	app.mu.Lock()
	app.lifecycle = applicationRunning
	app.mu.Unlock()

	if err := app.SetPluginEnabled(nil, "vendor.alpha", true); err == nil || !strings.Contains(err.Error(), "context is required") {
		t.Fatalf("SetPluginEnabled(nil) error = %v, want context-required error", err)
	}
	if err := app.UpdatePluginConfig(nil, "vendor.alpha", pluginapi.Config{}); err == nil || !strings.Contains(err.Error(), "context is required") {
		t.Fatalf("UpdatePluginConfig(nil) error = %v, want context-required error", err)
	}
	if got := harness.manager.pluginCalls(); len(got) != 0 {
		t.Fatalf("manager calls after nil contexts = %v, want none", got)
	}

	for _, call := range []struct {
		name string
		call func() error
	}{
		{name: "enable", call: func() error { return app.SetPluginEnabled(context.Background(), "vendor.alpha", true) }},
		{name: "disable", call: func() error { return app.SetPluginEnabled(context.Background(), "vendor.alpha", false) }},
		{name: "update", call: func() error {
			return app.UpdatePluginConfig(context.Background(), "vendor.alpha", pluginapi.Config{Revision: 1, Data: []byte(`{"gain":1}`)})
		}},
	} {
		t.Run(call.name, func(t *testing.T) {
			err := call.call()
			if !errors.Is(err, managerErr) {
				t.Fatalf("operation error = %v, want errors.Is(_, %v)", err, managerErr)
			}
			if !strings.Contains(err.Error(), "vendor.alpha") {
				t.Fatalf("operation error = %q, want plugin ID", err)
			}
		})
	}
}

func TestApplicationPluginReadsReturnOwnedCopies(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	harness.manager.snapshots = []plugins.RuntimeSnapshot{{ID: "vendor.alpha", Name: "Alpha"}}
	harness.manager.configs = map[string]pluginapi.Config{
		"vendor.alpha": {Revision: 2, Data: []byte(`{"gain":2}`)},
	}
	app := harness.newApp(t)

	values := app.Plugins()
	values[0].Name = "caller mutation"
	if got := app.Plugins()[0].Name; got != "Alpha" {
		t.Fatalf("Plugins() aliases Manager snapshots: %q", got)
	}

	config, ok := app.PluginConfig("vendor.alpha")
	if !ok || config.Revision != 2 || string(config.Data) != `{"gain":2}` {
		t.Fatalf("PluginConfig() = %#v, %v", config, ok)
	}
	config.Data[2] = 'X'
	again, _ := app.PluginConfig("vendor.alpha")
	if string(again.Data) != `{"gain":2}` {
		t.Fatalf("PluginConfig() aliases Manager config: %q", again.Data)
	}
	if _, ok := app.PluginConfig("missing"); ok {
		t.Fatal("PluginConfig() reported unknown plugin present")
	}
}

func TestApplicationPluginSubscriptionPublishesInitialLatestOwnedSnapshots(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	harness.manager.snapshots = []plugins.RuntimeSnapshot{{ID: "vendor.alpha", Name: "Alpha"}}
	app := harness.newApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	updates := app.SubscribePlugins(ctx)
	if capacity := cap(updates); capacity != 1 {
		t.Fatalf("SubscribePlugins() capacity = %d, want 1", capacity)
	}
	initial := receiveApplicationPluginSnapshots(t, updates)
	if got := initial[0].Name; got != "Alpha" {
		t.Fatalf("initial snapshots = %#v, want Alpha", initial)
	}
	initial[0].Name = "caller mutation"

	harness.manager.setSnapshots([]plugins.RuntimeSnapshot{{ID: "vendor.alpha", Name: "Bravo"}})
	harness.manager.events <- plugins.Event{Type: plugins.EventPluginStateChanged, PluginID: "vendor.alpha"}
	updated := receiveApplicationPluginSnapshots(t, updates)
	if got := updated[0].Name; got != "Bravo" {
		t.Fatalf("updated snapshots = %#v, want Bravo", updated)
	}
	if got := app.Plugins()[0].Name; got != "Bravo" {
		t.Fatalf("Plugins() after subscriber mutation = %q, want Bravo", got)
	}
}

func TestApplicationPluginSubscriptionCoalescesAndCloses(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	harness.manager.snapshots = []plugins.RuntimeSnapshot{{ID: "vendor.alpha", Name: "initial"}}
	app := harness.newApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	updates := app.SubscribePlugins(ctx)
	_ = receiveApplicationPluginSnapshots(t, updates)

	for _, name := range []string{"one", "two", "three"} {
		harness.manager.setSnapshots([]plugins.RuntimeSnapshot{{ID: "vendor.alpha", Name: name}})
		harness.manager.events <- plugins.Event{Type: plugins.EventPluginStateChanged, PluginID: "vendor.alpha"}
	}
	// List increments its counter before the subscriber publishes. The next
	// unbuffered event can only be accepted after that publication, and a
	// log event does not enqueue another snapshot.
	harness.manager.events <- plugins.Event{Type: plugins.EventPluginLog, PluginID: "vendor.alpha"}
	awaitApplicationPluginListCalls(t, harness.manager, 4)
	latest := receiveApplicationPluginSnapshots(t, updates)
	if got := latest[0].Name; got != "three" {
		t.Fatalf("coalesced snapshots = %#v, want latest three", latest)
	}
	select {
	case value := <-updates:
		t.Fatalf("subscription retained stale snapshot %#v", value)
	default:
	}

	cancel()
	awaitApplicationPluginSubscriptionClosed(t, updates)
}

func TestApplicationPluginSubscriptionIgnoresLogsAndClosesWithManager(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	harness.manager.snapshots = []plugins.RuntimeSnapshot{{ID: "vendor.alpha", Name: "Alpha"}}
	app := harness.newApp(t)
	updates := app.SubscribePlugins(context.Background())
	_ = receiveApplicationPluginSnapshots(t, updates)

	harness.manager.setSnapshots([]plugins.RuntimeSnapshot{{ID: "vendor.alpha", Name: "log ignored"}})
	harness.manager.events <- plugins.Event{Type: plugins.EventPluginLog, PluginID: "vendor.alpha"}
	select {
	case value := <-updates:
		t.Fatalf("log event published snapshots %#v", value)
	case <-time.After(20 * time.Millisecond):
	}

	close(harness.manager.events)
	awaitApplicationPluginSubscriptionClosed(t, updates)
}

func TestApplicationPluginSubscriptionClosesDuringApplicationClose(t *testing.T) {
	harness := newApplicationHarness(t, "", nil)
	harness.manager.snapshots = []plugins.RuntimeSnapshot{{ID: "vendor.alpha", Name: "Alpha"}}
	app := harness.newApp(t)
	app.mu.Lock()
	app.lifecycle = applicationRunning
	app.mu.Unlock()
	updates := app.SubscribePlugins(context.Background())
	_ = receiveApplicationPluginSnapshots(t, updates)

	if err := app.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	awaitApplicationPluginSubscriptionClosed(t, updates)
}

func receiveApplicationPluginSnapshots(t *testing.T, updates <-chan []plugins.RuntimeSnapshot) []plugins.RuntimeSnapshot {
	t.Helper()
	select {
	case snapshots, ok := <-updates:
		if !ok {
			t.Fatal("plugin subscription closed unexpectedly")
		}
		return snapshots
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for plugin snapshots")
		return nil
	}
}

func awaitApplicationPluginListCalls(t *testing.T, manager *fakeApplicationManager, want int) {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		if manager.listCalls() >= want {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("Manager List calls = %d, want at least %d", manager.listCalls(), want)
		case <-time.After(time.Millisecond):
		}
	}
}

func awaitApplicationPluginSubscriptionClosed(t *testing.T, updates <-chan []plugins.RuntimeSnapshot) {
	t.Helper()
	select {
	case _, ok := <-updates:
		if ok {
			t.Fatal("plugin subscription delivered a value after closure, want closed channel")
		}
	case <-time.After(time.Second):
		t.Fatal("plugin subscription did not close")
	}
}

func receiveApplicationStatus(t *testing.T, updates <-chan Status) Status {
	t.Helper()
	select {
	case status, ok := <-updates:
		if !ok {
			t.Fatal("status subscription closed unexpectedly")
		}
		return status
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for application status")
		return Status{}
	}
}

func awaitApplicationLifecycle(t *testing.T, updates <-chan Status, lifecycle LifecycleState) Status {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		select {
		case status, ok := <-updates:
			if !ok {
				t.Fatalf("status subscription closed before lifecycle %q", lifecycle)
			}
			if status.Lifecycle == lifecycle {
				return status
			}
		case <-deadline:
			t.Fatalf("timed out waiting for lifecycle %q", lifecycle)
		}
	}
}

func receiveApplicationSignal(t *testing.T, signal <-chan struct{}, operation string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for %s", operation)
	}
}

func receiveApplicationError(t *testing.T, result <-chan error, operation string) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for %s", operation)
		return nil
	}
}

type applicationHarness struct {
	trace       *applicationTrace
	failFactory string
	factoryErr  error
	tracking    *fakeApplicationTracking
	manager     *fakeApplicationManager
	osc         *fakeApplicationOSC
	coordinator *fakeApplicationCoordinator
	pipeline    *fakeApplicationPipeline
	planner     *fakeApplicationPlanner
}

func newApplicationHarness(t *testing.T, failFactory string, factoryErr error) *applicationHarness {
	t.Helper()
	trace := &applicationTrace{}
	return &applicationHarness{
		trace:       trace,
		failFactory: failFactory,
		factoryErr:  factoryErr,
		tracking:    &fakeApplicationTracking{trace: trace, merged: make(chan tracking.MergedFrame)},
		manager:     &fakeApplicationManager{trace: trace, events: make(chan plugins.Event)},
		osc: &fakeApplicationOSC{
			trace:         trace,
			avatarChanges: make(chan osc.AvatarChange),
			events:        make(chan osc.ControllerEvent),
		},
		coordinator: &fakeApplicationCoordinator{trace: trace},
		pipeline:    &fakeApplicationPipeline{},
		planner:     &fakeApplicationPlanner{},
	}
}

func (h *applicationHarness) newApp(t *testing.T) *Application {
	t.Helper()
	app := newApplicationForTest(t, validApplicationConfig(t), h.dependencies())
	h.trace.reset()
	return app
}

func newApplicationForTest(t testing.TB, config Config, dependencies applicationDependencies) *Application {
	t.Helper()
	app, err := newApplication(config, dependencies)
	if err != nil {
		t.Fatalf("newApplication() error = %v", err)
	}
	return app
}

func (h *applicationHarness) dependencies() applicationDependencies {
	failed := func(name string) error {
		if h.failFactory == name {
			return h.factoryErr
		}
		return nil
	}
	return applicationDependencies{
		newTracking: func() (applicationTracking, error) {
			h.trace.add("construct.tracking")
			return h.tracking, failed("tracking")
		},
		newFrameSink: func(applicationTracking) (plugins.FrameSink, error) {
			h.trace.add("construct.frame-sink")
			if err := failed("frame-sink"); err != nil {
				return nil, err
			}
			return fakeApplicationFrameSink{}, nil
		},
		newPluginManager: func(normalizedConfig, plugins.FrameSink) (applicationPluginManager, error) {
			h.trace.add("construct.plugins")
			return h.manager, failed("plugins")
		},
		newPipeline: func(processing.Config) (framePipeline, error) {
			h.trace.add("construct.processing")
			return h.pipeline, failed("processing")
		},
		newPlanner: func(avatar.PlannerConfig) (activationPlanner, error) {
			h.trace.add("construct.avatar")
			return h.planner, failed("avatar")
		},
		newOSC: func(config osc.ControllerConfig) (applicationOSC, error) {
			if config.CatalogMode == osc.CatalogExternal {
				h.trace.add("construct.osc.external")
			} else {
				h.trace.add("construct.osc.wrong-mode")
			}
			return h.osc, failed("osc")
		},
		newInstaller: func(applicationPluginManager, applicationTracking, applicationOSC, time.Duration) (*planInstaller, error) {
			h.trace.add("construct.installer")
			if err := failed("installer"); err != nil {
				return nil, err
			}
			return &planInstaller{}, nil
		},
		newCoordinator: func(activationPlanner, *planInstaller, framePipeline, applicationTracking, applicationOSC, *statusStore, func() time.Time) (applicationCoordinator, error) {
			h.trace.add("construct.coordinator")
			return h.coordinator, failed("coordinator")
		},
		newTicker: func(time.Duration) applicationTicker {
			return &fakeApplicationTicker{ticks: make(chan time.Time)}
		},
		now: func() time.Time { return time.Unix(100, 0) },
	}
}

func (h *applicationHarness) lifecycleCalls() int {
	count := 0
	for _, operation := range h.trace.snapshot() {
		if strings.Contains(operation, ".start") || strings.Contains(operation, ".close") || strings.Contains(operation, ".cancel") || strings.Contains(operation, ".join") {
			count++
		}
	}
	return count
}

type applicationTrace struct {
	mu         sync.Mutex
	operations []string
}

func (t *applicationTrace) add(operation string) {
	t.mu.Lock()
	t.operations = append(t.operations, operation)
	t.mu.Unlock()
}

func (t *applicationTrace) snapshot() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.operations...)
}

func (t *applicationTrace) reset() {
	t.mu.Lock()
	t.operations = nil
	t.mu.Unlock()
}

type fakeApplicationTracking struct {
	trace  *applicationTrace
	merged chan tracking.MergedFrame
}

func (*fakeApplicationTracking) Submit(string, uint64, trackingmodel.TrackingFrame) error { return nil }
func (*fakeApplicationTracking) SetGeneration(uint64) error                               { return nil }
func (*fakeApplicationTracking) RemoveSource(string)                                      {}
func (t *fakeApplicationTracking) SubscribeMerged(context.Context) <-chan tracking.MergedFrame {
	t.trace.add("subscribe.merged")
	return t.merged
}

type fakeApplicationFrameSink struct{}

func (fakeApplicationFrameSink) Submit(string, uint64, trackingmodel.TrackingFrame) {}

type fakeApplicationManager struct {
	trace         *applicationTrace
	events        chan plugins.Event
	startErr      error
	closeErr      error
	enableErr     error
	disableErr    error
	updateErr     error
	onPluginCall  func()
	mu            sync.Mutex
	snapshots     []plugins.RuntimeSnapshot
	configs       map[string]pluginapi.Config
	pluginCallLog []fakeApplicationPluginCall
	listCount     int
	closeErrs     []error
	closeCtxs     []error
	eventsClosed  sync.Once
}

type fakeApplicationPluginCall struct {
	operation string
	id        string
	config    pluginapi.Config
}

func (m *fakeApplicationManager) Start(context.Context) error {
	m.trace.add("plugins.start")
	return m.startErr
}

func (m *fakeApplicationManager) Close(ctx context.Context) error {
	m.trace.add("plugins.close")
	m.eventsClosed.Do(func() { close(m.events) })
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeCtxs = append(m.closeCtxs, ctx.Err())
	if len(m.closeErrs) != 0 {
		err := m.closeErrs[0]
		m.closeErrs = m.closeErrs[1:]
		return err
	}
	return m.closeErr
}

func (m *fakeApplicationManager) List() []plugins.RuntimeSnapshot {
	m.trace.add("plugins.list")
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listCount++
	return m.snapshots
}

func (m *fakeApplicationManager) PluginConfig(id string) (pluginapi.Config, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	config, ok := m.configs[id]
	return config, ok
}

func (m *fakeApplicationManager) Enable(_ context.Context, id string) error {
	m.recordPluginCall(fakeApplicationPluginCall{operation: "enable", id: id})
	return m.enableErr
}

func (m *fakeApplicationManager) Disable(_ context.Context, id string) error {
	m.recordPluginCall(fakeApplicationPluginCall{operation: "disable", id: id})
	return m.disableErr
}

func (m *fakeApplicationManager) UpdateConfig(_ context.Context, id string, config pluginapi.Config) error {
	m.recordPluginCall(fakeApplicationPluginCall{operation: "update", id: id, config: config})
	return m.updateErr
}

func (m *fakeApplicationManager) recordPluginCall(call fakeApplicationPluginCall) {
	m.mu.Lock()
	m.pluginCallLog = append(m.pluginCallLog, call)
	onPluginCall := m.onPluginCall
	m.mu.Unlock()
	if onPluginCall != nil {
		onPluginCall()
	}
}

func (m *fakeApplicationManager) pluginCalls() []fakeApplicationPluginCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	calls := make([]fakeApplicationPluginCall, len(m.pluginCallLog))
	copy(calls, m.pluginCallLog)
	for index := range calls {
		calls[index].config = calls[index].config.Clone()
	}
	return calls
}

func (m *fakeApplicationManager) listCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listCount
}

func (m *fakeApplicationManager) setSnapshots(snapshots []plugins.RuntimeSnapshot) {
	m.mu.Lock()
	m.snapshots = append([]plugins.RuntimeSnapshot(nil), snapshots...)
	m.mu.Unlock()
}

func (m *fakeApplicationManager) closeContextErrors() []error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]error(nil), m.closeCtxs...)
}

func (*fakeApplicationManager) SetActive(context.Context, string, bool) error {
	return nil
}
func (*fakeApplicationManager) UpdateSubscription(context.Context, string, pluginapi.Subscription) error {
	return nil
}
func (m *fakeApplicationManager) Subscribe(context.Context) <-chan plugins.Event {
	m.trace.add("subscribe.plugins")
	return m.events
}

type fakeApplicationOSC struct {
	mu            sync.Mutex
	trace         *applicationTrace
	avatarChanges chan osc.AvatarChange
	events        chan osc.ControllerEvent
	startErr      error
	closeErr      error
	onStart       func()
	startEntered  chan struct{}
	releaseStart  chan struct{}
	closeCalled   chan struct{}
	status        osc.OSCStatus
	startedStatus osc.OSCStatus
	closedStatus  osc.OSCStatus
	onStatus      func()
}

func (o *fakeApplicationOSC) Start(context.Context) error {
	o.trace.add("osc.start")
	if o.onStart != nil {
		o.onStart()
	}
	if o.startEntered != nil {
		close(o.startEntered)
	}
	if o.releaseStart != nil {
		<-o.releaseStart
	}
	o.mu.Lock()
	o.status = o.startedStatus
	o.mu.Unlock()
	return o.startErr
}

func (o *fakeApplicationOSC) Close(context.Context) error {
	o.trace.add("osc.close")
	if o.closeCalled != nil {
		select {
		case o.closeCalled <- struct{}{}:
		default:
		}
	}
	o.mu.Lock()
	o.status = o.closedStatus
	o.mu.Unlock()
	return o.closeErr
}

func (o *fakeApplicationOSC) Events() <-chan osc.ControllerEvent {
	o.trace.add("subscribe.osc")
	return o.events
}

func (o *fakeApplicationOSC) AvatarChanges(context.Context) <-chan osc.AvatarChange {
	o.trace.add("subscribe.avatar")
	return o.avatarChanges
}

func (*fakeApplicationOSC) ClearRuntime()                         {}
func (*fakeApplicationOSC) InstallCatalog(*osc.Catalog) error     { return nil }
func (*fakeApplicationOSC) Publish(uint64, osc.ValueSource) error { return nil }
func (o *fakeApplicationOSC) Status() osc.OSCStatus {
	o.mu.Lock()
	status := o.status
	onStatus := o.onStatus
	o.mu.Unlock()
	if onStatus != nil {
		onStatus()
	}
	return status
}

type fakeApplicationCoordinator struct {
	trace      *applicationTrace
	startErr   error
	joinErr    error
	mu         sync.Mutex
	ready      chan struct{}
	done       chan struct{}
	cancelled  chan struct{}
	joinErrs   []error
	joinCtxs   []error
	reconciled []plugins.RuntimeSnapshot
}

func (c *fakeApplicationCoordinator) Start(ctx context.Context, _ coordinatorInputs) error {
	c.trace.add("coordinator.start")
	if c.startErr != nil {
		return c.startErr
	}
	c.mu.Lock()
	c.ready = make(chan struct{})
	c.done = make(chan struct{})
	c.cancelled = make(chan struct{})
	ready := c.ready
	done := c.done
	cancelled := c.cancelled
	c.mu.Unlock()
	go func() {
		c.trace.add("coordinator.ready")
		close(ready)
		<-ctx.Done()
		c.trace.add("coordinator.cancel")
		close(cancelled)
		close(done)
	}()
	return nil
}

func (c *fakeApplicationCoordinator) Ready() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ready
}

func (c *fakeApplicationCoordinator) Reconcile(snapshots []plugins.RuntimeSnapshot) {
	c.trace.add("coordinator.reconcile")
	c.mu.Lock()
	c.reconciled = append([]plugins.RuntimeSnapshot(nil), snapshots...)
	c.mu.Unlock()
}

func (c *fakeApplicationCoordinator) reconciledSnapshots() []plugins.RuntimeSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]plugins.RuntimeSnapshot(nil), c.reconciled...)
}

func (c *fakeApplicationCoordinator) joinContextErrors() []error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]error(nil), c.joinCtxs...)
}

func (c *fakeApplicationCoordinator) cancelledSignal() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cancelled
}

func (c *fakeApplicationCoordinator) Join(ctx context.Context) error {
	c.mu.Lock()
	done := c.done
	c.joinCtxs = append(c.joinCtxs, ctx.Err())
	if len(c.joinErrs) != 0 {
		err := c.joinErrs[0]
		c.joinErrs = c.joinErrs[1:]
		c.mu.Unlock()
		c.trace.add("coordinator.join")
		return err
	}
	c.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	c.trace.add("coordinator.join")
	return c.joinErr
}

type fakeApplicationPipeline struct{}

func (*fakeApplicationPipeline) ProcessAt(tracking.MergedFrame, int64) (processing.CanonicalFrame, error) {
	return processing.CanonicalFrame{}, nil
}

type fakeApplicationPlanner struct{}

func (*fakeApplicationPlanner) Activate(string) activation { return activation{} }

type fakeApplicationTicker struct {
	ticks chan time.Time
}

func (t *fakeApplicationTicker) C() <-chan time.Time { return t.ticks }
func (*fakeApplicationTicker) Stop()                 {}
