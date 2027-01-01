//go:build linux

package controller

import (
	"fmt"
	"os"
	"syscall"
)

// KVM_GET_API_VERSION = _IO(KVMIO, 0x00) on ARM64 and x86 Linux.
// Probe as the controller UID. An Android virtualization feature flag
// alone is insufficient to run arbitrary guests with QEMU.
func probeKVM() error {
	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if os.IsNotExist(err) {
		return fmt.Errorf("This host has no /dev/kvm")
	}
	if err != nil {
		return fmt.Errorf("Cannot open /dev/kvm: %w", err)
	}
	defer f.Close()
	version, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), 0xae00, 0)
	if errno != 0 {
		return fmt.Errorf("KVM API unavailable: %v", errno)
	}
	if version != 12 {
		return fmt.Errorf("Unsupported KVM API version %d", version)
	}
	return nil
}
