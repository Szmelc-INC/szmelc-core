package apps

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The user's own PATH lives in the registry; new windows and terminal tabs
// read it from there.
const envKey = `Environment`

func expandEnv(s string) string {
	if v, err := registry.ExpandString(s); err == nil {
		return v
	}
	return s
}

// UserPathHas reports whether dir is in the user's saved PATH.
func UserPathHas(dir string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, envKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Path")
	if err != nil {
		return false
	}
	_, add := pathWith(v, dir, expandEnv)
	return !add
}

// AddUserPath puts dir into the user's saved PATH, so that new windows and tabs
// find its commands. It reports whether anything changed.
func AddUserPath(dir string) (bool, error) {
	return editUserPath(func(v string) (string, bool) { return pathWith(v, dir, expandEnv) })
}

// RemoveUserPath takes dir out of the user's saved PATH.
func RemoveUserPath(dir string) (bool, error) {
	return editUserPath(func(v string) (string, bool) { return pathWithout(v, dir, expandEnv) })
}

func editUserPath(edit func(string) (string, bool)) (bool, error) {
	return editPath(registry.CURRENT_USER, envKey, edit)
}

// machineEnvKey holds the PATH of all users; writing it needs Administrator.
const machineEnvKey = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`

func editPath(root registry.Key, key string, edit func(string) (string, bool)) (bool, error) {
	k, _, err := registry.CreateKey(root, key, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	v, typ, err := k.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, err
	}
	nv, changed := edit(v)
	if !changed {
		return false, nil
	}
	// Keep %VARS% working: the usual type of this value is REG_EXPAND_SZ.
	if typ == registry.SZ {
		err = k.SetStringValue("Path", nv)
	} else {
		err = k.SetExpandStringValue("Path", nv)
	}
	if err != nil {
		return false, err
	}
	announceEnv()
	return true, nil
}

// announceEnv tells running programs (Explorer, Windows Terminal) that the
// environment changed, so that what they start next sees the new PATH.
func announceEnv() {
	env, _ := windows.UTF16PtrFromString("Environment")
	const hwndBroadcast, wmSettingChange, smtoAbortIfHung = 0xffff, 0x001a, 0x0002
	var result uintptr
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 2000, uintptr(unsafe.Pointer(&result)))
}
