//go:build windows

package update

import (
	"time"

	"golang.org/x/sys/windows"
)

func waitForExit(pid int, limit time.Duration) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return true // already gone
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, uint32(limit.Milliseconds()))
	return ev == windows.WAIT_OBJECT_0
}
