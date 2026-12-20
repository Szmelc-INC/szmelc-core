package catalog

import "strings"

// Compare orders two versions the way pacman's vercmp does ([epoch:]version[-rel]):
// negative when a is older than b. Versions such as r83.7b42cf2 are not SemVer,
// so this is the only ordering that agrees with the package manager.
func Compare(a, b string) int {
	if a == b {
		return 0
	}
	ea, va, ra := split(a)
	eb, vb, rb := split(b)
	if c := segments(ea, eb); c != 0 {
		return c
	}
	if c := segments(va, vb); c != 0 || ra == "" || rb == "" {
		return c
	}
	return segments(ra, rb)
}

func split(v string) (epoch, ver, rel string) {
	epoch, ver = "0", strings.TrimPrefix(v, "v")
	if e, r, ok := strings.Cut(ver, ":"); ok && strings.Trim(e, "0123456789") == "" {
		epoch, ver = e, r
	}
	if i := strings.LastIndexByte(ver, '-'); i >= 0 {
		ver, rel = ver[:i], ver[i+1:]
	}
	return
}

func digit(c byte) bool { return c >= '0' && c <= '9' }
func alnum(c byte) bool { return digit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// segments is rpmvercmp: runs of digits compare as numbers, runs of letters as
// text, and a number beats letters.
func segments(a, b string) int {
	if a == b {
		return 0
	}
	for a != "" && b != "" {
		i, j := 0, 0
		for i < len(a) && !alnum(a[i]) {
			i++
		}
		for j < len(b) && !alnum(b[j]) {
			j++
		}
		a, b = a[i:], b[j:]
		if a == "" || b == "" {
			break
		}
		if i != j { // a longer separator is newer
			return i - j
		}
		num := digit(a[0])
		same := func(c byte) bool { return alnum(c) && digit(c) == num }
		i, j = 0, 0
		for i < len(a) && same(a[i]) {
			i++
		}
		for j < len(b) && same(b[j]) {
			j++
		}
		if j == 0 {
			if num {
				return 1
			}
			return -1
		}
		x, y := a[:i], b[:j]
		a, b = a[i:], b[j:]
		if num {
			x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
			if len(x) != len(y) {
				return len(x) - len(y)
			}
		}
		if c := strings.Compare(x, y); c != 0 {
			return c
		}
	}
	switch {
	case a == "" && b == "":
		return 0
	// What is left decides: 1.0a is older than 1.0, 1.0.1 is newer.
	case b == "" && !letter(a), a == "" && letter(b):
		return 1
	}
	return -1
}

func letter(s string) bool { return s != "" && alnum(s[0]) && !digit(s[0]) }
