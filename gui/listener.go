package main

import (
	"errors"
	"fmt"

	"github.com/bacnh85/monctl/internal/service"
	"github.com/bacnh85/monctl/internal/settings"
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

// startListening starts handling signal keys. It does nothing when no slot is
// configured, so the keys stay free for other programs, or when already
// listening. No monitor is needed yet: the panel may be showing another
// computer, so it is looked up when a signal arrives.
func (a *App) startListening() error {
	a.listenMu.Lock()
	defer a.listenMu.Unlock()
	if a.stopSignals != nil {
		return nil
	}
	st, err := a.settingsStore()
	if err != nil {
		return err
	}
	if len(st.Snapshot().SlotInputs) == 0 {
		return nil
	}
	a.listening.Store(true)
	stop, err := a.signals.Start(a.onSignal)
	if err != nil {
		a.listening.Store(false)
		return err
	}
	a.stopSignals = stop
	return nil
}

// stopListening releases the signal keys. Signals still waiting for the DDC
// bus are dropped.
func (a *App) stopListening() error {
	a.listenMu.Lock()
	defer a.listenMu.Unlock()
	if a.stopSignals == nil {
		return nil
	}
	a.listening.Store(false)
	stop := a.stopSignals
	a.stopSignals = nil
	return stop()
}

// onSignal handles one signal key press. A failed switch is only logged:
// retrying later could move the screen when nobody expects it.
func (a *App) onSignal(slot int) {
	if err := a.switchToSlot(slot); err != nil {
		a.logError("switch to slot %d: %v", slot, err)
	}
}

// switchToSlot writes the input source mapped to slot to every monitor. The
// current input is not read first; that would only delay the switch.
func (a *App) switchToSlot(slot int) error {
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
	switched, err := a.writeAll(ctl, input)
	for _, m := range switched {
		// Best-effort, as in SetInput: the switch itself already succeeded.
		_ = st.RecordInputSwitch(settings.MonitorID(m.Description), inputKey(input))
	}
	return err
}

// writeAll writes val to every monitor and returns those that accepted it.
// One failing monitor does not keep the others from switching.
func (a *App) writeAll(ctl service.Control, val string) ([]monitor.Info, error) {
	a.ddcMu.Lock()
	defer a.ddcMu.Unlock()
	if !a.listening.Load() {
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
