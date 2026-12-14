package good

import (
	"io"
	"runtime/pprof"
)

func profile(w io.Writer) error {
	return pprof.Lookup("heap").WriteTo(w, 0)
}
