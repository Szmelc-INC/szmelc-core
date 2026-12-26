package apps

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// launchDirs asks Windows for the folders: Desktop may be moved (OneDrive).
func launchDirs() (dirs, error) {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil {
		return dirs{}, err
	}
	desktop, _ := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	h, _ := os.UserHomeDir()
	return dirs{Menu: filepath.Join(programs, "Szmelc"), Desktop: desktop, Icons: filepath.Join(DataDir(), "icons"), Home: h}, nil
}

// Shortcuts are made with the shell's own ShellLink object through its
// Unicode interface, IShellLinkW. (WScript.Shell, the usual way from scripts,
// turns names and paths into the ANSI code page: C:\Users\Michał breaks.)

var (
	clsidShellLink  = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW   = windows.GUID{Data1: 0x000214f9, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile  = windows.GUID{Data1: 0x0000010b, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	procCoCreateIns = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
)

// Method numbers in the interfaces' tables (IUnknown takes 0-2).
const (
	mQueryInterface   = 0
	mRelease          = 2
	mGetPath          = 3
	mGetDescription   = 6
	mSetDescription   = 7
	mGetWorkingDir    = 8
	mSetWorkingDir    = 9
	mGetArguments     = 10
	mSetArguments     = 11
	mGetIconLocation  = 16
	mSetIconLocation  = 17
	mSetPath          = 20
	mPersistFileLoad  = 5
	mPersistFileSave  = 6
	clsctxInprocServe = 1
)

// comObject is a COM interface pointer: its first word points to the table
// of methods.
type comObject struct{ methods *[32]uintptr }

func (o *comObject) call(m int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.methods[m], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(hr) < 0 {
		return fmt.Errorf("COM error %#x", uint32(hr))
	}
	return nil
}

func (o *comObject) release() { _ = o.call(mRelease) }

// setString calls a method that takes one string.
func (o *comObject) setString(m int, s string, more ...uintptr) error {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return err
	}
	err = o.call(m, append([]uintptr{uintptr(unsafe.Pointer(p))}, more...)...)
	runtime.KeepAlive(p)
	return err
}

// withShellLink runs f with a new ShellLink object and its IPersistFile, on
// one thread with COM ready.
func withShellLink(f func(link, file *comObject) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	switch err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err {
	case nil, syscall.Errno(1): // S_FALSE: this thread had COM already
		defer windows.CoUninitialize()
	case syscall.Errno(0x80010106): // RPC_E_CHANGED_MODE: usable as it is
	default:
		return fmt.Errorf("CoInitializeEx: %w", err)
	}
	var link, file *comObject
	hr, _, _ := procCoCreateIns.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, clsctxInprocServe,
		uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if int32(hr) < 0 || link == nil {
		return fmt.Errorf("creating a ShellLink: COM error %#x", uint32(hr))
	}
	defer link.release()
	if err := link.call(mQueryInterface, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&file))); err != nil {
		return err
	}
	defer file.release()
	return f(link, file)
}

// runShortcuts writes .lnk files.
var runShortcuts = func(list []shortcut) error {
	for _, s := range list {
		if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
			return err
		}
		err := withShellLink(func(link, file *comObject) error {
			for _, set := range []struct {
				m    int
				v    string
				more []uintptr
			}{
				{mSetPath, s.Target, nil},
				{mSetArguments, s.Args, nil},
				{mSetWorkingDir, s.Dir, nil},
				{mSetIconLocation, s.Icon, []uintptr{0}},
				{mSetDescription, s.Desc, nil},
			} {
				if err := link.setString(set.m, set.v, set.more...); err != nil {
					return err
				}
			}
			_ = os.Remove(s.Path) // overwriting would keep the old capitals of the name
			return file.setString(mPersistFileSave, s.Path, 1)
		})
		if err != nil {
			return fmt.Errorf("shortcut %s: %w", s.Path, err)
		}
	}
	return nil
}
