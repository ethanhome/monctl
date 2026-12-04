package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/bacnh85/monctl/internal/settings"
	"github.com/bacnh85/monctl/monitor"
)

// fakeSignals stands in for the system-wide signal keys.
type fakeSignals struct {
	startErr error
	stopErr  error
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
	return func() error { f.stops++; return f.stopErr }, nil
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
	if err := a.updateListening(); err != nil {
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
	if err := a.updateListening(); !errors.Is(err, taken) {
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
	if err := a.updateListening(); err != nil {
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

// setSlot changes one slot the way the settings dialog does.
func setSlot(t *testing.T, a *App, slot int, input string) ListenView {
	t.Helper()
	v, err := a.SetSlotInput(slot, input)
	if err != nil {
		t.Fatalf("slot %d to %q: %v", slot, input, err)
	}
	return v
}

func TestChangedSlotAppliesToNextSignal(t *testing.T) {
	f := newFake()
	a, sig := newListeningApp(t, f, allSlots)
	setSlot(t, a, 1, "usb-c")
	sig.onSlot(1)
	if got := f.writes[monitor.VCPInput]; got != 0x18 {
		t.Errorf("wrote 0x%02X, want 0x18", got)
	}
	if sig.starts != 1 || sig.stops != 0 {
		t.Errorf("%d starts, %d stops: the keys must stay claimed", sig.starts, sig.stops)
	}
}

func TestSignalKeysAreHeldOnlyWhileASlotIsConfigured(t *testing.T) {
	f := newFake()
	a, sig := newListeningApp(t, f, nil)
	setSlot(t, a, 1, "hdmi2")
	if sig.starts != 1 {
		t.Fatalf("%d starts after configuring the first slot, want 1", sig.starts)
	}
	sig.onSlot(1)
	if got := f.writes[monitor.VCPInput]; got != 0x12 {
		t.Errorf("wrote 0x%02X, want 0x12", got)
	}
	setSlot(t, a, 3, "dp1")
	setSlot(t, a, 1, "")
	if sig.stops != 0 {
		t.Error("keys released although slot 3 is still configured")
	}
	setSlot(t, a, 3, "")
	if sig.stops != 1 {
		t.Errorf("%d stops after clearing the last slot, want 1", sig.stops)
	}
}

func TestListeningProblemIsReportedAndKeepsTheChoice(t *testing.T) {
	f := newFake()
	a, sig := newListeningApp(t, f, nil)
	if v := a.GetListenState(); v != (ListenView{}) {
		t.Errorf("no slot configured: got %+v, want no problem", v)
	}

	sig.startErr = errSignalKeysTaken
	want := ListenView{Reason: "taken", Error: errSignalKeysTaken.Error()}
	if v := setSlot(t, a, 1, "hdmi2"); v != want {
		t.Errorf("got %+v, want %+v", v, want)
	}
	if v := a.GetListenState(); v != want {
		t.Errorf("reopened settings: got %+v, want %+v", v, want)
	}
	s, err := a.GetSettings()
	if err != nil || s.SlotInputs[1] != "hdmi2" {
		t.Errorf("saved %v, %v; want slot 1 on hdmi2", s.SlotInputs, err)
	}
	if err := a.SetInput(0, "dp1"); err != nil {
		t.Errorf("manual switch: %v", err)
	}
	if err := a.SetBrightness(0, 60); err != nil {
		t.Errorf("brightness: %v", err)
	}

	// The other program is gone: the next change listens again.
	sig.startErr = nil
	if v := setSlot(t, a, 3, "dp1"); v != (ListenView{}) {
		t.Errorf("after recovery: got %+v, want no problem", v)
	}
}

func TestListeningProblemReasons(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{errors.Join(errSignalKeysTaken, errors.New("release failed")), "taken"},
		{errSignalsUnsupported, "unsupported"},
		{errors.New("OSStatus -50"), "other"},
	} {
		a, sig := newListeningApp(t, newFake(), nil)
		sig.startErr = tc.err
		v := setSlot(t, a, 1, "hdmi2")
		if v.Reason != tc.want || v.Error != tc.err.Error() {
			t.Errorf("%v: got %+v, want reason %q", tc.err, v, tc.want)
		}
	}
}

func TestFailedReleaseIsReported(t *testing.T) {
	a, sig := newListeningApp(t, newFake(), map[int]string{1: "hdmi2"})
	sig.stopErr = errors.New("OSStatus -50")
	if v := setSlot(t, a, 1, ""); v.Reason != "other" || v.Error != "OSStatus -50" {
		t.Errorf("got %+v, want the release error", v)
	}
}

func TestSlotChoicesSurviveReopeningTheApp(t *testing.T) {
	// Without a monitor, as while the panel shows another computer.
	f := newFake()
	f.infos = nil
	a, _ := newListeningApp(t, f, nil)
	setSlot(t, a, 1, "hdmi2")
	setSlot(t, a, 2, "hdmi1")
	setSlot(t, a, 2, "")

	st, err := settings.Open(a.st.Path())
	if err != nil {
		t.Fatal(err)
	}
	reopened := newTestApp(t, f)
	reopened.st = st
	s, err := reopened.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if want := map[int]string{1: "hdmi2"}; !maps.Equal(s.SlotInputs, want) {
		t.Errorf("got %v, want %v", s.SlotInputs, want)
	}
}

func TestFailedSaveKeepsThePreviousChoice(t *testing.T) {
	f := newFake()
	a, sig := newListeningApp(t, f, nil)
	// Saving stops working once the settings directory is replaced by a file.
	dir := filepath.Join(t.TempDir(), "monctl")
	st, err := settings.Open(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	a.st = st
	setSlot(t, a, 1, "hdmi2")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := a.SetSlotInput(1, "dp1"); err == nil {
		t.Fatal("want the save error")
	}
	if _, err := a.SetSlotInput(1, ""); err == nil {
		t.Fatal("want the save error")
	}
	if s, err := a.GetSettings(); err != nil || s.SlotInputs[1] != "hdmi2" {
		t.Errorf("got %v, %v; want the saved choice", s.SlotInputs, err)
	}
	sig.onSlot(1)
	if got := f.writes[monitor.VCPInput]; got != 0x12 {
		t.Errorf("wrote 0x%02X, want 0x12", got)
	}
}
