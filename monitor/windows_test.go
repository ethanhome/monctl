//go:build windows

package monitor

import "testing"

// Go aborts the process after 2000 Windows callbacks, so listing monitors must
// not create one per call.
func TestEnumMonitorsManyTimes(t *testing.T) {
	for range 2100 {
		if _, err := enumMonitors(); err != nil {
			t.Fatal(err)
		}
	}
}
