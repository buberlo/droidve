//go:build !linux

package controller

import "errors"

func probeKVM() error { return errors.New("KVM requires a compatible Linux or Android host") }
