package main

/*
#cgo LDFLAGS: -framework Carbon
#include "signals_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"sync/atomic"
)

const eventHotKeyExistsErr = -9878

func newSignalSource() signalSource { return carbonSignals{} }

// carbonSignals claims the signal keys as Carbon hot keys. Hot keys belong to
// the process, so only one Start can be active at a time.
type carbonSignals struct{}

// presses carries key presses from the main thread to the active Start.
var presses atomic.Pointer[chan int]

func (carbonSignals) Start(onSlot func(int)) (func() error, error) {
	ch := make(chan int, 1)
	if !presses.CompareAndSwap(nil, &ch) {
		return nil, errors.New("signal keys are already claimed by this process")
	}
	if code := C.monctlClaimSignalKeys(); code != 0 {
		presses.Store(nil)
		if code == eventHotKeyExistsErr {
			return nil, errors.New("signal keys F16-F18 may be in use by another program")
		}
		return nil, fmt.Errorf("register signal keys F16-F18: OSStatus %d", int(code))
	}
	go func() {
		for slot := range ch {
			onSlot(slot)
		}
	}()
	return func() error {
		// Once this returns, the main thread no longer sends on ch.
		code := C.monctlReleaseSignalKeys()
		presses.Store(nil)
		close(ch)
		if code != 0 {
			return fmt.Errorf("release signal keys F16-F18: OSStatus %d", int(code))
		}
		return nil
	}, nil
}

// monctlSignalKeyPressed runs on the main thread and must not block it. When
// a switch is still in progress only the newest press is kept.
//
//export monctlSignalKeyPressed
func monctlSignalKeyPressed(slot C.int) {
	p := presses.Load()
	if p == nil {
		return
	}
	select {
	case <-*p:
	default:
	}
	*p <- int(slot) // never blocks: this thread is the only sender
}
