package provider

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// The providers of one machine share a clock that nobody can set: the time
// since its boot. Linux only.
const clockBoottime = 7 // CLOCK_BOOTTIME

// bootID names the boot the clock counts from; on another machine, or after a
// reboot, it is another one.
var bootID = sync.OnceValues(func() (string, error) {
	text, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", fmt.Errorf("the id of the boot of the machine: %w", err)
	}
	id := strings.TrimSpace(string(text))
	if id == "" {
		return "", errors.New("the id of the boot of the machine is empty")
	}
	return id, nil
})

// machineNow returns the boot of the machine and the nanoseconds since it.
func machineNow() (boot string, since int64, err error) {
	boot, err = bootID()
	if err != nil {
		return "", 0, err
	}
	var now syscall.Timespec
	_, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, clockBoottime, uintptr(unsafe.Pointer(&now)), 0)
	if errno != 0 {
		return "", 0, fmt.Errorf("the clock of the machine since its boot: %w", errno)
	}
	return boot, now.Nano(), nil
}
