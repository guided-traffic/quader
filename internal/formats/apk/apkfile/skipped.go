package apkfile

import "fmt"

// Skipped are the entries of an index a decoder left out, each alone, because they do not read (formats/alpine.md Q-APK-8170): how many,
// and why the first.
type Skipped struct {
	Count int
	First error
}

// Skip leaves out the entry at place n of the index, counted from 1, for err.
func (s *Skipped) Skip(n int, err error) {
	if s.Count == 0 {
		s.First = fmt.Errorf("entry %d: %w", n, err)
	}
	s.Count++
}

// Refusal is the error of an index that has entries and of which none was read: it is no index of packages. read is how many were.
func (s *Skipped) Refusal(read int) error {
	if s.Count == 0 || read > 0 {
		return nil
	}
	return fmt.Errorf("none of the index's %d entries reads; %w", s.Count, s.First)
}
