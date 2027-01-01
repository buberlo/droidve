// Play isolated low-level test pulses through Windows' normal audio stack.
package main

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

func main() {
	const rate = 48000
	const frames = rate * 3
	data := make([]byte, 44+frames*4)
	put := func(at, n int) { binary.LittleEndian.PutUint32(data[at:], uint32(n)) }
	copy(data, "RIFF")
	put(4, len(data)-8)
	copy(data[8:], "WAVEfmt ")
	put(16, 16)
	put(20, 1|(2<<16))
	put(24, rate)
	put(28, rate*4)
	put(32, 4|(16<<16))
	copy(data[36:], "data")
	put(40, frames*4)
	for i := rate / 2; i < frames; i += rate / 2 {
		for j := 0; j < 96; j++ {
			sample := uint16(1200 - j*12)
			if j >= 48 {
				sample = 0 - sample
			}
			channel := i / (rate / 2) % 2
			binary.LittleEndian.PutUint16(data[44+(i+j)*4+channel*2:], sample)
		}
	}
	play := syscall.NewLazyDLL("winmm.dll").NewProc("PlaySoundW")
	var ok uintptr
	if play.Find() == nil {
		ok, _, _ = play.Call(uintptr(unsafe.Pointer(&data[0])), 0, 6) // SND_MEMORY | SND_NODEFAULT
		runtime.KeepAlive(data)
	}
	title, _ := syscall.UTF16PtrFromString("DroidVE playback check")
	body, _ := syscall.UTF16PtrFromString(fmt.Sprintf("%s / 48 kHz stereo / PlaySound result %d", runtime.GOARCH, ok))
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0)
	runtime.KeepAlive(body)
	runtime.KeepAlive(title)
}
