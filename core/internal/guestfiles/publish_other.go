//go:build !linux && !darwin

package guestfiles

import "os"

func publishExclusive(root *os.Root, _ int, stage, name string) error {
	return root.Link(stage, name)
}
