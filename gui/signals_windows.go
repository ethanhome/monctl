package main

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	modNoRepeat = 0x4000 // MOD_NOREPEAT: holding the key reports one press
	wmQuit      = 0x0012
	wmHotKey    = 0x0312
)

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	procRegisterHotKey    = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey  = user32.NewProc("UnregisterHotKey")
	procGetMessage        = user32.NewProc("GetMessageW")
	procPostThreadMessage = user32.NewProc("PostThreadMessageW")
)

// signalKeys are VK_F16, VK_F17 and VK_F18. Index + 1 is the target slot; the
// keyboard firmware uses the same order.
var signalKeys = [...]uintptr{0x7F, 0x80, 0x81}

// message mirrors Win32 MSG.
type message struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

func newSignalSource() signalSource { return windowsSignals{} }

// windowsSignals claims the signal keys with RegisterHotKey. Windows delivers
// hot keys to the thread that registered them and only that thread can release
// them, so each Start owns a thread, separate from the one Wails runs its
// window on.
type windowsSignals struct{}

func (windowsSignals) Start(onSlot func(int)) (func() error, error) {
	var tid uint32
	claimed := make(chan error)
	released := make(chan error, 1)
	presses := make(chan int, 1)
	go func() {
		// Never unlocked: the thread ends with this goroutine, and Windows
		// then drops its message queue and any key it still holds.
		runtime.LockOSThread()
		tid = windows.GetCurrentThreadId()
		err := claimSignalKeys()
		claimed <- err
		if err != nil {
			return
		}
		forwardPresses(presses)
		released <- releaseSignalKeys(len(signalKeys))
		close(presses)
	}()
	if err := <-claimed; err != nil {
		return nil, err
	}
	go func() {
		for slot := range presses {
			onSlot(slot)
		}
	}()
	return func() error {
		if ok, _, err := procPostThreadMessage.Call(uintptr(tid), wmQuit, 0, 0); ok == 0 {
			return fmt.Errorf("release signal keys F16-F18: %w", err)
		}
		return <-released
	}, nil
}

// claimSignalKeys registers all signal keys for the calling thread, or none.
func claimSignalKeys() error {
	for i, vk := range signalKeys {
		ok, _, err := procRegisterHotKey.Call(0, uintptr(i+1), modNoRepeat, vk)
		if ok != 0 {
			continue
		}
		if errors.Is(err, windows.ERROR_HOTKEY_ALREADY_REGISTERED) {
			err = errSignalKeysTaken
		} else {
			err = fmt.Errorf("register signal key F%d: %w", 16+i, err)
		}
		return errors.Join(err, releaseSignalKeys(i))
	}
	return nil
}

// releaseSignalKeys gives back the first n signal keys, which the calling
// thread must hold.
func releaseSignalKeys(n int) error {
	var errs []error
	for i := range n {
		if ok, _, err := procUnregisterHotKey.Call(0, uintptr(i+1)); ok == 0 {
			errs = append(errs, fmt.Errorf("release signal key F%d: %w", 16+i, err))
		}
	}
	return errors.Join(errs...)
}

// forwardPresses sends the calling thread's key presses to presses until the
// thread is told to quit.
func forwardPresses(presses chan int) {
	var msg message
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 { // 0 is WM_QUIT, -1 an error
			return
		}
		if msg.message == wmHotKey {
			sendNewest(presses, int(msg.wParam))
		}
	}
}
