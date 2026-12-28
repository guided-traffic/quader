package apkfile

// Buffer is what a writer builds in memory and cannot size beforehand, a compressed file: every growth is charged before it is made
// (formats/alpine.md Q-APK-45341). It grows by doubling, so what it charged in all is less than four times what it holds, the copies it
// grew out of included. A buffer is for one goroutine; the zero value charges nobody.
type Buffer struct {
	charge func(n int64) error
	b      []byte
	err    error
}

// NewBuffer returns an empty buffer that charges its memory with charge; nil charges nobody.
func NewBuffer(charge func(n int64) error) *Buffer { return &Buffer{charge: charge} }

// Write appends p. It returns the error of the charge as it is, and every later Write returns the same error.
func (b *Buffer) Write(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	if need := len(b.b) + len(p); need > cap(b.b) {
		room := max(2*cap(b.b), need)
		if b.err = Charge(b.charge, int64(room)); b.err != nil {
			return 0, b.err
		}
		b.b = append(make([]byte, 0, room), b.b...)
	}
	b.b = append(b.b, p...)
	return len(p), nil
}

// Bytes is what was written.
func (b *Buffer) Bytes() []byte { return b.b }

// Charge asks charge for n bytes; nil charges nobody.
func Charge(charge func(n int64) error, n int64) error {
	if charge == nil {
		return nil
	}
	return charge(n)
}
