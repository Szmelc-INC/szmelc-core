//go:build !linux && !windows

package procs

import (
	"runtime"
	"time"
)

// sample asks ps; its %cpu is per core, so it is spread over all CPUs.
func (s *Sampler) sample() (Snapshot, error) {
	out, err := output("ps", "-axww", "-o", "pid=,ppid=,user=,%cpu=,rss=,etime=,args=")
	snap := Snapshot{CPU: -1, Note: "cpu as ps reports it"}
	if err != nil {
		return snap, err
	}
	snap.Procs = parsePS(out, time.Now())
	n := float64(runtime.NumCPU())
	sum := 0.0
	for i := range snap.Procs {
		snap.Procs[i].CPU /= n
		sum += snap.Procs[i].CPU
	}
	snap.CPU = min(1, sum/100)
	return snap, nil
}
