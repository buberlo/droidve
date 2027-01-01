//go:build !linux

package gateway

import "time"

func elapsed() (time.Duration, error) { return time.Duration(time.Now().UnixNano()), nil }
