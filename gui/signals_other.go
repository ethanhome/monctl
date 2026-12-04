//go:build !darwin && !windows

package main

func newSignalSource() signalSource { return unsupportedSignals{} }

type unsupportedSignals struct{}

func (unsupportedSignals) Start(func(int)) (func() error, error) {
	return nil, errSignalsUnsupported
}
