//go:build !darwin

package main

import (
	"fmt"
	"runtime"
)

func newSignalSource() signalSource { return unsupportedSignals{} }

type unsupportedSignals struct{}

func (unsupportedSignals) Start(func(int)) (func() error, error) {
	return nil, fmt.Errorf("keyboard signals are not supported on %s", runtime.GOOS)
}
