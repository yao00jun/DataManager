//go:build windows

package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

func attachParentConsoleIfNeeded() {
	hOut, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	// When stdout is already redirected to a pipe/file (e.g. `cli env > .env`), preserve it as-is.
	if err == nil && hOut != 0 && hOut != windows.InvalidHandle {
		return
	}

	const attachParentProcess = ^uint32(0) // (DWORD)-1
	procAttachConsole := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")
	r1, _, _ := procAttachConsole.Call(uintptr(attachParentProcess))
	if r1 != 0 {
		if f, oErr := os.OpenFile("CONOUT$", os.O_WRONLY, 0); oErr == nil {
			os.Stdout = f
			os.Stderr = f
		}
	}
}
