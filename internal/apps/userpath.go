package apps

import "strings"

// samePath compares two PATH entries the way Windows does: without case and
// without a trailing separator.
func samePath(a, b string) bool {
	trim := func(s string) string { return strings.TrimRight(strings.TrimSpace(s), `\/`) }
	return strings.EqualFold(trim(a), trim(b))
}

// pathWith returns a ;-separated PATH value with dir at the end, and whether it
// had to be added. expand resolves %VARS% so that an entry written as
// %LOCALAPPDATA%\... counts as the same directory.
func pathWith(list, dir string, expand func(string) string) (string, bool) {
	for _, e := range strings.Split(list, ";") {
		if samePath(e, dir) || samePath(expand(e), dir) {
			return list, false
		}
	}
	list = strings.TrimRight(list, ";")
	if list == "" {
		return dir, true
	}
	return list + ";" + dir, true
}

// pathWithout returns the PATH value without dir, and whether it was there.
func pathWithout(list, dir string, expand func(string) string) (string, bool) {
	var keep []string
	found := false
	for _, e := range strings.Split(list, ";") {
		if samePath(e, dir) || samePath(expand(e), dir) {
			found = true
			continue
		}
		if e != "" {
			keep = append(keep, e)
		}
	}
	if !found {
		return list, false
	}
	return strings.Join(keep, ";"), true
}
