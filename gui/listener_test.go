package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/bacnh85/monctl/monitor"
)

// fakeSignals stands in for the system-wide signal keys.
type fakeSignals struct {
	startErr error
	starts   int
	stops    int
	onSlot   func(int)
}

func (f *fakeSignals) Start(onSlot func(int)) (func() error, error) {
	f.starts++
	if f.startErr != nil {
		return nil, f.startErr
	}
	f.onSlot = onSlot
	return func() error { f.stops++; return nil }, nil
}

// newListeningApp returns an app with the given slot mapping whose listener
// was started, as happens when the GUI opens.
func newListeningApp(t *testing.T, f *fakeCtrl, slots map[int]string) (*App, *fakeSignals) {
	t.Helper()
	a := newTestApp(t, f)
	for slot, input := range slots {
		if err := a.st.SetSlotInput(slot, input); err != nil {
			t.Fatal(err)
		}
	}
	sig := &fakeSignals{}
	a.signals = sig
	if err := a.startListening(); err != nil {
		t.Fatal(err)
	}
	return a, sig
}

var allSlots = map[int]string{1: "hdmi2", 2: "hdmi1", 3: "dp1"}

func TestSignalSwitchesToConfiguredInput(t *testing.T) {
	f := newFake()
	_, sig := newListeningApp(t, f, allSlots)
	for slot, want := range map[int]byte{1: 0x12, 2: 0x11, 3: 0x0F} {
		sig.onSlot(slot)
		if got := f.writes[monitor.VCPInput]; got != want {
			t.Errorf("slot %d: wrote 0x%02X, want 0x%02X", slot, got, want)
		}
	}
}

func TestSignalForUnconfiguredSlotWritesNothing(t *testing.T) {
	f := newFake()
	a, sig := newListeningApp(t, f, map[int]string{1: "hdmi2"})
	sig.onSlot(3)
	if len(f.writes) != 0 {
		t.Errorf("wrote %v", f.writes)
	}
	if got := a.st.RecentInputs("Test Panel"); len(got) != 0 {
		t.Errorf("recorded %v", got)
	}
}

func TestNoConfiguredSlotLeavesSignalKeysFree(t *testing.T) {
	_, sig := newListeningApp(t, newFake(), nil)
	if sig.starts != 0 {
		t.Error("signal keys claimed although no slot is configured")
	}
}

func TestSignalSwitchReadsNothingAndRecordsRecentOrder(t *testing.T) {
	f := newFake()
	a, sig := newListeningApp(t, f, allSlots)
	sig.onSlot(1)
	sig.onSlot(3)
	if len(f.reads) != 0 {
		t.Errorf("signal switch must not read from the monitor: %v", f.reads)
	}
	// The mapping applies to every monitor.
	for _, id := range []string{"Test Panel", "Second"} {
		if got, want := a.st.RecentInputs(id), []string{"dp1", "hdmi2"}; !slices.Equal(got, want) {
			t.Errorf("%s: recent %v, want %v", id, got, want)
		}
	}
}

func TestSignalAfterFailedWriteStillWorks(t *testing.T) {
	f := newFake()
	a, sig := newListeningApp(t, f, allSlots)
	f.setErr = errors.New("ddc down")
	sig.onSlot(1)
	if got := a.st.RecentInputs("Test Panel"); len(got) != 0 {
		t.Errorf("failed switch must not be recorded: %v", got)
	}
	if f.attempts != len(f.infos) {
		t.Errorf("%d write attempts for %d monitors, want one each", f.attempts, len(f.infos))
	}
	f.setErr = nil
	sig.onSlot(3)
	if got := f.writes[monitor.VCPInput]; got != 0x0F {
		t.Errorf("wrote 0x%02X, want 0x0F", got)
	}
}

func TestSignalWithoutMonitorStillWorksLater(t *testing.T) {
	f := newFake()
	infos := f.infos
	f.infos = nil
	_, sig := newListeningApp(t, f, allSlots)
	sig.onSlot(1)
	f.infos = infos
	if len(f.writes) != 0 {
		t.Errorf("missed switch was replayed: %v", f.writes)
	}
	sig.onSlot(3)
	if got := f.writes[monitor.VCPInput]; got != 0x0F {
		t.Errorf("wrote 0x%02X, want 0x0F", got)
	}
}

func TestListeningFailureKeepsManualControls(t *testing.T) {
	f := newFake()
	a := newTestApp(t, f)
	if err := a.st.SetSlotInput(1, "hdmi2"); err != nil {
		t.Fatal(err)
	}
	taken := errors.New("signal key taken")
	a.signals = &fakeSignals{startErr: taken}
	if err := a.startListening(); !errors.Is(err, taken) {
		t.Errorf("got %v, want the reason", err)
	}
	if err := a.SetInput(0, "dp1"); err != nil {
		t.Errorf("manual switch: %v", err)
	}
	if err := a.SetBrightness(0, 60); err != nil {
		t.Errorf("brightness: %v", err)
	}
}

func TestStopListeningIgnoresLaterSignals(t *testing.T) {
	f := newFake()
	a, sig := newListeningApp(t, f, allSlots)
	if err := a.stopListening(); err != nil {
		t.Fatal(err)
	}
	if sig.stops != 1 {
		t.Errorf("signal keys released %d times, want 1", sig.stops)
	}
	// A press already on its way when listening stopped.
	sig.onSlot(1)
	if len(f.writes) != 0 {
		t.Errorf("wrote %v after stopping", f.writes)
	}
	// Listening can be started again, as after a failed relaunch. That must
	// not revive a press from before the stop.
	late := sig.onSlot
	if err := a.startListening(); err != nil {
		t.Fatal(err)
	}
	late(3)
	if len(f.writes) != 0 {
		t.Errorf("stale press wrote %v after a restart", f.writes)
	}
	sig.onSlot(1)
	if got := f.writes[monitor.VCPInput]; got != 0x12 {
		t.Errorf("after restart: wrote 0x%02X, want 0x12", got)
	}
}
