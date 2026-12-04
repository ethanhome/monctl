package main

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/bacnh85/monctl/internal/service"
	"github.com/bacnh85/monctl/monitor"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// signalSource delivers the signal keys the keyboard firmware sends just
// before it leaves this computer for another slot: F16, F17 and F18 for
// target slots 1, 2 and 3.
type signalSource interface {
	// Start claims all signal keys, or none of them when it fails. onSlot is
	// called once per key press with the target slot, never concurrently, and
	// may block. stop releases the keys.
	Start(onSlot func(slot int)) (stop func() error, err error)
}

var (
	errSignalKeysTaken    = errors.New("signal keys F16-F18 may be in use by another program")
	errSignalsUnsupported = errors.New("keyboard signals are not supported on this platform")
)

// sendNewest hands a key press to the goroutine that switches, without
// blocking the thread the system delivers keys on. While a switch is still in
// progress only the newest press is kept. presses must have a buffer of one
// and no other sender.
func sendNewest(presses chan int, slot int) {
	select {
	case <-presses:
	default:
	}
	presses <- slot
}

// ListenView is the listening problem shown in the settings dialog. It is
// empty while there is none, which includes having no slot configured.
type ListenView struct {
	// Reason is a stable code ("taken", "unsupported", "other") the frontend
	// turns into text.
	Reason string `json:"reason"`
	// Error is the raw detail, which matters when Reason is "other".
	Error string `json:"error"`
}

func listenView(err error) ListenView {
	if err == nil {
		return ListenView{}
	}
	v := ListenView{Reason: "other", Error: err.Error()}
	switch {
	case errors.Is(err, errSignalKeysTaken):
		v.Reason = "taken"
	case errors.Is(err, errSignalsUnsupported):
		v.Reason = "unsupported"
	}
	return v
}

// GetListenState returns the current listening problem, if any.
func (a *App) GetListenState() ListenView {
	a.listenMu.Lock()
	defer a.listenMu.Unlock()
	return listenView(a.listenErr)
}

// SetSlotInput saves the input source a keyboard slot switches to; an empty
// input means the slot never switches. The change applies to the next signal.
// An error means it was not saved. A listening problem does not undo the
// saved choice and is reported in the view instead.
func (a *App) SetSlotInput(slot int, input string) (ListenView, error) {
	st, err := a.settingsStore()
	if err != nil {
		return ListenView{}, err
	}
	if err := st.SetSlotInput(slot, input); err != nil {
		return ListenView{}, err
	}
	return listenView(a.syncListening()), nil
}

// syncListening brings listening in line with the saved slots: the signal
// keys are claimed while at least one slot is configured and otherwise stay
// free for other programs. No monitor is needed yet: the panel may be showing
// another computer, so it is looked up when a signal arrives.
func (a *App) syncListening() (err error) {
	a.listenMu.Lock()
	defer a.listenMu.Unlock()
	defer func() {
		a.listenErr = err
		if err != nil {
			a.logError("listen for keyboard signals: %v", err)
		}
	}()
	st, err := a.settingsStore()
	if err != nil {
		return err
	}
	if len(st.Snapshot().SlotInputs) == 0 {
		return a.releaseSignals()
	}
	if a.stopSignals != nil {
		return nil
	}
	// stopped belongs to this start only, so restarting cannot revive a press
	// that was still waiting when listening stopped.
	var stopped atomic.Bool
	release, err := a.signals.Start(func(slot int) {
		// A failed switch is only logged: retrying later could move the
		// screen when nobody expects it.
		if err := a.switchToSlot(slot, &stopped); err != nil {
			a.logError("switch to slot %d: %v", slot, err)
		}
	})
	if err != nil {
		return err
	}
	a.stopSignals = func() error {
		stopped.Store(true)
		return release()
	}
	return nil
}

// stopListening releases the signal keys. Signals still waiting for the DDC
// bus are dropped.
func (a *App) stopListening() error {
	a.listenMu.Lock()
	defer a.listenMu.Unlock()
	return a.releaseSignals()
}

// syncListeningAndNotify brings listening up to date when the UI did not ask for it
// and tells the UI the outcome.
func (a *App) syncListeningAndNotify() {
	v := listenView(a.syncListening())
	if a.ctx != nil {
		wruntime.EventsEmit(a.ctx, "listen:state", v)
	}
}

// releaseSignals is stopListening for callers that hold listenMu.
func (a *App) releaseSignals() error {
	if a.stopSignals == nil {
		return nil
	}
	stop := a.stopSignals
	a.stopSignals = nil
	return stop()
}

// switchToSlot writes the input source mapped to slot to every monitor. The
// current input is not read first; that would only delay the switch.
func (a *App) switchToSlot(slot int, stopped *atomic.Bool) error {
	st, err := a.settingsStore()
	if err != nil {
		return err
	}
	input, ok := st.Snapshot().SlotInputs[slot]
	if !ok {
		return nil
	}
	ctl, err := service.LookupControl("input")
	if err != nil {
		return err
	}
	switched, err := a.writeAll(ctl, input, stopped)
	for _, m := range switched {
		// Best-effort, as in SetInput: the switch itself already succeeded.
		recordSwitch(st, m, input)
	}
	return err
}

// writeAll writes val to every monitor and returns those that accepted it.
// One failing monitor does not keep the others from switching.
func (a *App) writeAll(ctl service.Control, val string, stopped *atomic.Bool) ([]monitor.Info, error) {
	a.ddcMu.Lock()
	defer a.ddcMu.Unlock()
	if stopped.Load() {
		return nil, nil // stopped while waiting for the bus
	}
	targets, err := a.svc.Targets(0)
	if err != nil {
		return nil, err
	}
	var done []monitor.Info
	var errs []error
	for _, m := range targets {
		if _, err := a.svc.Set(m, ctl, val); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", m.Description, err))
			continue
		}
		done = append(done, m)
	}
	return done, errors.Join(errs...)
}

func (a *App) logError(format string, args ...any) {
	if a.ctx != nil {
		wruntime.LogErrorf(a.ctx, format, args...)
	}
}
