package gateway

import (
	"time"

	"golang.org/x/sys/unix"
)

// CLOCK_BOOTTIME includes Android suspend without following wall-clock edits.
func elapsed() (time.Duration, error) {
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &now); err != nil {
		return 0, err
	}
	return time.Duration(now.Nano()), nil
}
