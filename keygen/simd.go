package keygen

import (
	"fmt"
	"io"
	"slices"
	"time"
)

// BenchmarkSIMD compares the previous and current search paths with the
// same targets. Resolve CPU features (including the IFMA self-test) and
// set up the tables before the timed runs. No search counters are consumed.
func (c *Cruncher) BenchmarkSIMD(out io.Writer) {
	before, after := New(c.Options, 0), New(c.Options, 0)
	before.Scalar, after.Scalar = false, false
	before.Fast11, after.Fast11 = true, false
	for _, trial := range []*Cruncher{before, after} {
		trial.WordMap = c.WordMap
		trial.RegexpMap = c.RegexpMap
	}
	size := after.search().size
	old, current := before.Backend(), after.Backend()
	fmt.Fprintf(out, "Block %d, fast.11 path [%s], fast.13 [%s]\n", size, old, current)
	if old == current {
		fmt.Fprintln(out, "Same CPU backend. No eight-lane IFMA measurement.")
	} else {
		fmt.Fprintln(out, "AVX512-IFMA startup self-test passed.")
	}
	useGroups := false
	s := after.search()
	if s.firstPair != nil && (current == "AVX2 x4" || current == "AVX512-IFMA x8") {
		useGroups = newGroupFilter(s.filter) != nil
	}
	fmt.Fprintf(out, "Early group filter on fast.13: %t\n", useGroups)
	fmt.Fprintln(out, "5 rounds per path, alternating order, 250 ms warmup + 2 s measured. All rates in keys/s.")
	comparePaths(out, func(legacy bool) int64 {
		trial := after
		if legacy {
			trial = before
		}
		trial.measure(size, 250*time.Millisecond)
		rate, _ := trial.measure(size, 2*time.Second)
		return rate
	})
}

func comparePaths(out io.Writer, run func(bool) int64) {
	var prev, next [5]int64
	for i := range prev {
		if i%2 == 0 {
			prev[i], next[i] = run(true), run(false)
		} else {
			next[i], prev[i] = run(false), run(true)
		}
		fmt.Fprintf(out, "Round %d   fast.11 path %10d   fast.13 %10d\n", i+1, prev[i], next[i])
	}
	slices.Sort(prev[:])
	slices.Sort(next[:])
	fmt.Fprintf(out, "Median    fast.11 path %10d   fast.13 %10d   change %+.1f%%\n", prev[2], next[2], 100*(float64(next[2])/float64(prev[2])-1))
}
