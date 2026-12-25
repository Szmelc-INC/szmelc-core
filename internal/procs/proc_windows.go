package procs

// sample asks tasklist, which knows names, pids and memory but not CPU use.
func (s *Sampler) sample() (Snapshot, error) {
	out, err := output("tasklist", "/fo", "csv", "/nh")
	snap := Snapshot{CPU: -1, Note: "tasklist does not report cpu, users or parents"}
	if err != nil {
		return snap, err
	}
	snap.Procs = parseTasklist(out)
	for i := range snap.Procs {
		snap.Procs[i].CPU = -1
	}
	return snap, nil
}
