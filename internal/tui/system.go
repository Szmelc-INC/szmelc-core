package tui

// newSystemTabs are the tabs of the System dashboard section, before Tools.
// Placeholder: replaced by the real tabs.
func newSystemTabs(env *Env) []Tab {
	return []Tab{
		&stubTab{"dashboard", "Dashboard", "Dashboard: coming in this release."},
		&stubTab{"hardware", "Hardware", "Hardware: coming in this release."},
		&stubTab{"firmware", "Firmware", "Firmware: coming in this release."},
		&stubTab{"software", "Software", "Software: coming in this release."},
	}
}
