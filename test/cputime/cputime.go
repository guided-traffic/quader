// Package cputime measures the CPU time of the calling thread, for the unit tests that hold work to a time or to a growth with its
// input (Q-ARCH-702). The difference of two readings is the time the code ran on a processor, without the time the scheduler gave the
// processor to other work: on a host at a load of 40 to 60 most of a call's wall clock is that waiting, and a ratio or a percentile of
// wall clocks measured the host.
package cputime
