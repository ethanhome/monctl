package main

import (
	"errors"
	"runtime"
	"testing"
	"time"
)

var procKeybdEvent = user32.NewProc("keybd_event")

func keyDown(vk uintptr) { _, _, _ = procKeybdEvent.Call(vk, 0, 0, 0) }
func keyUp(vk uintptr)   { _, _, _ = procKeybdEvent.Call(vk, 0, 2, 0) }

func startSignals(t *testing.T) (slots chan int, stop func() error) {
	t.Helper()
	slots = make(chan int, 10)
	stop, err := windowsSignals{}.Start(func(slot int) { slots <- slot })
	if err != nil {
		t.Fatal(err)
	}
	return slots, stop
}

func wantSlot(t *testing.T, slots chan int, want int) {
	t.Helper()
	select {
	case got := <-slots:
		if got != want {
			t.Errorf("got slot %d, want %d", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("no signal for slot %d", want)
	}
}

func wantNoSlot(t *testing.T, slots chan int) {
	t.Helper()
	select {
	case got := <-slots:
		t.Errorf("unexpected signal for slot %d", got)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestWindowsSignalKeysReportTheirSlotOncePerPress(t *testing.T) {
	slots, stop := startSignals(t)
	for i, vk := range signalKeys {
		keyDown(vk)
		wantSlot(t, slots, i+1)
		keyDown(vk) // auto-repeat while held
		wantNoSlot(t, slots)
		keyUp(vk)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	keyDown(signalKeys[0])
	keyUp(signalKeys[0])
	wantNoSlot(t, slots)
}

func TestWindowsSignalKeysCanBeClaimedAgainAfterStop(t *testing.T) {
	for range 3 {
		_, stop := startSignals(t)
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWindowsTakenSignalKeyReleasesTheOthers(t *testing.T) {
	// Another program holds the last key, so the first two are claimed before
	// the failure. Hot keys belong to a thread: this one plays that program.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const id = 100
	last := len(signalKeys) - 1
	if ok, _, err := procRegisterHotKey.Call(0, id, 0, signalKeys[last]); ok == 0 {
		t.Fatal(err)
	}
	defer procUnregisterHotKey.Call(0, id)

	_, err := windowsSignals{}.Start(func(int) {})
	if !errors.Is(err, errSignalKeysTaken) {
		t.Fatalf("got %v, want %v", err, errSignalKeysTaken)
	}
	if v := listenView(err); v.Reason != "taken" {
		t.Errorf("reason %q, want taken", v.Reason)
	}
	for i, vk := range signalKeys[:last] {
		if ok, _, err := procRegisterHotKey.Call(0, id+1, 0, vk); ok == 0 {
			t.Errorf("F%d is still held: %v", 16+i, err)
			continue
		}
		_, _, _ = procUnregisterHotKey.Call(0, id+1)
	}
}
