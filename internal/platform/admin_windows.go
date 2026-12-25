package platform

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IsAdmin reports whether this process runs elevated (as Administrator).
func IsAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

// RunAsAdmin starts this program again, elevated through UAC, with args, waits
// for it and returns its exit code. The elevated copy gets its own console.
func RunAsAdmin(args []string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 1, err
	}
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = syscall.EscapeArg(a)
	}
	dir, _ := os.Getwd()
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	params, _ := windows.UTF16PtrFromString(strings.Join(q, " "))
	wd, _ := windows.UTF16PtrFromString(dir)
	const seeMaskNoCloseProcess = 0x00000040
	info := shellExecuteInfo{
		mask: seeMaskNoCloseProcess, verb: verb, file: file, params: params, dir: wd, show: windows.SW_SHOWNORMAL,
	}
	info.size = uint32(unsafe.Sizeof(info))
	r, _, e := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		if errors.Is(e, windows.ERROR_CANCELLED) {
			return 1, errors.New("the Administrator prompt was cancelled, nothing was changed")
		}
		return 1, e
	}
	if info.process == 0 {
		return 0, nil
	}
	defer windows.CloseHandle(info.process)
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return 1, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return 1, err
	}
	return int(code), nil
}

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size      uint32
	mask      uint32
	hwnd      windows.Handle
	verb      *uint16
	file      *uint16
	params    *uint16
	dir       *uint16
	show      int32
	instApp   windows.Handle
	idList    uintptr
	class     *uint16
	keyClass  windows.Handle
	hotKey    uint32
	iconOrMon windows.Handle
	process   windows.Handle
}
