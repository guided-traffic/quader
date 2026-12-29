// Command covermerge merges Go coverage profiles into one with a line per block. With -coverpkg=./... every test binary writes
// every block of the module it reaches, and go test concatenates them: the unit tier's profile held each of its 186,872 blocks
// about 295 times (4.6 GB), and the coverage job spent its 15 minutes downloading and merging it. make test and
// make test-integration run this right after go test, so a profile is small where it is made; test/coverage/report.sh runs it
// across the profiles of a run.
//
//	go run ./internal/tools/covermerge -o .out/coverage/unit.out .out/coverage/unit.out
//	go run ./internal/tools/covermerge -o <profile> -pods <dir> <profile>
//
// -pods reads the coverage data in Go's binary form that the integration tier's binaries write through test/coverage/exec.sh -pods
// instead of a text profile each, every binary into a directory of its own below <dir>, as one more input (`go tool covdata textfmt`).
//
// A block's count is the largest count any input recorded, its statements the same in every input; the output is sorted. The
// inputs must share one mode line. The output may be one of the inputs: it is written beside it and renamed over it at the end.
// It is a developer tool, not part of the product.
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	out := flag.String("o", "", "the merged profile to write")
	pods := flag.String("pods", "", "a directory of directories of coverage data in Go's binary form, one per test binary (test/coverage/exec.sh -pods), merged as one more profile")
	flag.Parse()
	if *out == "" || flag.NArg() == 0 && *pods == "" {
		fmt.Fprintln(os.Stderr, "usage: covermerge -o <merged profile> [-pods <directory>] <profile>...")
		os.Exit(2)
	}
	if err := mergeWithPods(*out, *pods, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "covermerge:", err)
		os.Exit(1)
	}
}

// mergeWithPods merges the profiles ins and, when pods is set, the coverage data in the directories below it into out: one per test
// binary, those of binaries with the same meta-data hash read as one. A directory without a meta-data file (its binary did not reach
// its end) adds nothing.
func mergeWithPods(out, pods string, ins []string) error {
	if pods == "" {
		return mergeFiles(out, ins)
	}
	metas, err := filepath.Glob(filepath.Join(pods, "*", "covmeta.*"))
	if err != nil {
		return err
	}
	if len(metas) == 0 {
		if len(ins) == 0 {
			return fmt.Errorf("%s holds no coverage data and no profile is given", pods)
		}
		return mergeFiles(out, ins)
	}
	dirs := make([]string, len(metas))
	for i, meta := range metas {
		dirs[i] = filepath.Dir(meta)
	}
	slices.Sort(dirs)
	input := strings.Join(slices.Compact(dirs), ",")
	text, err := os.CreateTemp(filepath.Dir(out), filepath.Base(out)+".pods-*")
	if err != nil {
		return err
	}
	_ = text.Close()
	defer os.Remove(text.Name())
	cmd := exec.CommandContext(context.Background(), "go", "tool", "covdata", "textfmt", "-i="+input, "-o="+text.Name()) //nolint:gosec // G204: fixed program, paths of this run
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go tool covdata textfmt -i=%s: %w", input, err)
	}
	return mergeFiles(out, append(slices.Clone(ins), text.Name()))
}

// block is a block's statements and its largest count.
type block struct {
	stmts, count uint64
}

// merger holds the blocks of the profiles read so far.
type merger struct {
	mode   string
	index  map[string]int
	names  []string
	blocks []block
}

func newMerger() *merger { return &merger{index: map[string]int{}} }

// read adds a profile; name is the input's name in an error.
func (m *merger) read(name string, r io.Reader) error {
	br := bufio.NewReaderSize(r, 1<<20)
	first, err := br.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || first == "") {
		return fmt.Errorf("%s: no mode line", name)
	}
	mode := strings.TrimRight(first, "\n")
	switch mode {
	case "mode: set", "mode: count", "mode: atomic":
	default:
		return fmt.Errorf("%s: %q is no mode line of a coverage profile", name, mode)
	}
	if m.mode == "" {
		m.mode = mode
	} else if mode != m.mode {
		return fmt.Errorf("%s: %q, the profiles before it %q", name, mode, m.mode)
	}
	for n := 2; ; n++ {
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			return fmt.Errorf("%s:%d: a line longer than %d bytes", name, n, br.Size())
		}
		if len(line) > 0 {
			if perr := m.add(bytes.TrimRight(line, "\n")); perr != nil {
				return fmt.Errorf("%s:%d: %w", name, n, perr)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
}

// add takes one line "<file>:<start>,<end> <statements> <count>".
func (m *merger) add(line []byte) error {
	if len(line) == 0 {
		return nil
	}
	sp2 := bytes.LastIndexByte(line, ' ')
	sp1 := -1
	if sp2 > 0 {
		sp1 = bytes.LastIndexByte(line[:sp2], ' ')
	}
	if sp1 <= 0 {
		return fmt.Errorf("%q is no block of a coverage profile", line)
	}
	stmts, ok1 := parseUint(line[sp1+1 : sp2])
	count, ok2 := parseUint(line[sp2+1:])
	if !ok1 || !ok2 {
		return fmt.Errorf("%q is no block of a coverage profile", line)
	}
	key := line[:sp1]
	if i, ok := m.index[string(key)]; ok {
		b := &m.blocks[i]
		if b.stmts != stmts {
			return fmt.Errorf("%s has %d statements here and %d before: profiles of different sources", key, stmts, b.stmts)
		}
		b.count = max(b.count, count)
		return nil
	}
	m.index[string(key)] = len(m.blocks)
	m.names = append(m.names, string(key))
	m.blocks = append(m.blocks, block{stmts: stmts, count: count})
	return nil
}

// parseUint reads a decimal number without allocating: the unit profile has tens of millions of lines.
func parseUint(b []byte) (uint64, bool) {
	if len(b) == 0 || len(b) > 19 {
		return 0, false
	}
	var n uint64
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + uint64(c-'0')
	}
	return n, true
}

// write writes the mode line and one sorted line per block.
func (m *merger) write(w io.Writer) error {
	order := make([]int, len(m.names))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return strings.Compare(m.names[a], m.names[b]) })
	bw := bufio.NewWriterSize(w, 1<<20)
	fmt.Fprintln(bw, m.mode)
	for _, i := range order {
		b := m.blocks[i]
		fmt.Fprintf(bw, "%s %d %d\n", m.names[i], b.stmts, b.count)
	}
	return bw.Flush()
}

// mergeFiles merges the profiles ins into out.
func mergeFiles(out string, ins []string) error {
	m := newMerger()
	for _, in := range ins {
		if err := readFile(m, in); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(out), filepath.Base(out)+".merge-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := m.write(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil { //nolint:gosec // G302: a profile CI uploads, as go test writes it
		return err
	}
	return os.Rename(tmp.Name(), out)
}

func readFile(m *merger, name string) error {
	f, err := os.Open(name) //nolint:gosec // G304: a developer tool reads the profiles it is given
	if err != nil {
		return err
	}
	defer f.Close()
	return m.read(name, f)
}
