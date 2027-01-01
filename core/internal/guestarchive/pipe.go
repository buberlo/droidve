// Package guestarchive identifies process-local entries in Linux guest archives.
package guestarchive

import (
	"regexp"
	"strings"
)

var clrPipe = regexp.MustCompile(`^rootfs/tmp/clr-debug-pipe-[0-9]+-[0-9]+-(in|out)$`)

// DiagnosticPipe only matches guest-relative paths. Callers must also verify
// the entry is a FIFO so a regular file with the same name is preserved.
func DiagnosticPipe(name string) bool { return clrPipe.MatchString(name) }

// HostDiagnosticPipe restricts the exception to a single instance root.
func HostDiagnosticPipe(name string) bool {
	path, ok := strings.CutPrefix(name, "files/agent/instances/")
	if !ok {
		return false
	}
	id, rel, ok := strings.Cut(path, "/")
	return ok && id != "" && id != "." && id != ".." && DiagnosticPipe(rel)
}
