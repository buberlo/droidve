// Local, interactive benchmark for licensed Windows test environments.
package main

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

//go:embed fixture.txt
var fixture []byte

func main() {
	start := time.Now()
	var data [1024 * 1024]byte
	for i := range data {
		data[i] = fixture[i%len(fixture)]
	}
	digest := sha256.New()
	for i := 0; i < 32; i++ {
		digest.Write(data[:])
	}
	elapsed := time.Since(start)
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	title, _ := syscall.UTF16PtrFromString("DroidVE · Windows test 1")
	body, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Architecture   %s\n32 MiB SHA-256   %d ms\nGo heap   %d KiB\nResult   %x", runtime.GOARCH, elapsed.Milliseconds(), stats.HeapAlloc/1024, digest.Sum(nil)))
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x40)
	runtime.KeepAlive(body)
	runtime.KeepAlive(title)
}
