package scanner

import (
	"errors"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"syscall"
)

// Reaper ends every other process of the scanner's container when no analysis runs (Q-ARCH-530): a process the analyser started
// and that left its process group survives the group's kill, and could wait for the next image and its token. The scanner is the
// container's first process (no shell, no init, R-HA-065), so "every other process" is exactly what kill(-1) reaches, and orphans
// are its to reap. Anywhere else - a development process, a test - the same call would reach every process of the user, so the
// reaper does nothing unless the process is PID 1.
type Reaper struct {
	log *slog.Logger
	// Spare names the processes the reaper leaves alone: Grype's detectors, which keep the database open between detections
	// (R-VULN-057, ADR-371). While it names any, every other process is killed one by one instead of with kill(-1).
	Spare func() []int
	// procs lists the processes of the container; tests set it.
	procs func() ([]int, error)
	// pid1 says the process is its container's first; tests set it false.
	pid1 bool
	kill func(pid int, sig syscall.Signal) error
	wait func() (int, error)
}

// NewReaper returns the reaper of this process.
func NewReaper(log *slog.Logger) *Reaper {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Reaper{log: log, pid1: os.Getpid() == 1, kill: syscall.Kill, wait: reapOne, procs: procPIDs}
}

// Active reports whether the reaper acts: the process is its container's first.
func (r *Reaper) Active() bool { return r != nil && r.pid1 }

// Reap sends SIGKILL to every other process of the container and reaps what has ended. The caller holds every slot, so no analyser
// of a running call can be reached and no wait of exec.Cmd races the reaping.
func (r *Reaper) Reap() {
	if !r.Active() {
		return
	}
	var spare []int
	if r.Spare != nil {
		spare = r.Spare()
	}
	if len(spare) == 0 {
		if err := r.kill(-1, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			r.log.Warn("the scanner could not end the leftover processes of its container", "error", err)
		}
	} else {
		r.killAllBut(spare)
	}
	for n := 0; n < 1024; n++ {
		pid, err := r.wait()
		if pid <= 0 || err != nil {
			return
		}
		r.log.Warn("the scanner ended a process that outlived its analysis", "pid", pid)
	}
}

// killAllBut sends SIGKILL to every process of the container but this one and the spared ones.
func (r *Reaper) killAllBut(spare []int) {
	pids, err := r.procs()
	if err != nil {
		r.log.Warn("the scanner could not list the processes of its container", "error", err)
		return
	}
	self := os.Getpid()
	for _, pid := range pids {
		if pid == self || slices.Contains(spare, pid) {
			continue
		}
		if err := r.kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			r.log.Warn("the scanner could not end a leftover process of its container", "pid", pid, "error", err)
		}
	}
}

// procPIDs lists the processes of the container from /proc: the scanner is its first process, so /proc names the container's alone.
func procPIDs() ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var out []int
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err == nil && e.IsDir() && pid > 0 {
			out = append(out, pid)
		}
	}
	return out, nil
}

// reapOne waits for one ended child without blocking: 0 when none has ended.
func reapOne() (int, error) {
	var ws syscall.WaitStatus
	return syscall.Wait4(-1, &ws, syscall.WNOHANG, nil)
}
