package keygen

import (
	"fmt"
	"io"
	"slices"
	"time"
)

// Each round rotates the order. The search counters and outputs are isolated.
func (c *Cruncher) BenchmarkBlocks(out io.Writer) {
	const rounds = 3
	sizes := []int{64, 128, 256, 512, 1024, 2048, 4096}
	rates := make(map[int][]int64)
	fmt.Fprintf(out, "CPU path: 64-256 %s, 512-4096 %s\n", backend(64, c.Options), backend(512, c.Options))
	fmt.Fprintln(out, "3 rounds per size, 250 ms warmup + 1 s measured. Same search in every run.")
	for r := 0; r < rounds; r++ {
		fmt.Fprintf(out, "Round %d (block=keys/s)", r+1)
		for j := range sizes {
			n := sizes[(j+r*len(sizes)/rounds)%len(sizes)]
			c.measure(n, 250*time.Millisecond)
			rate, _ := c.measure(n, time.Second)
			rates[n] = append(rates[n], rate)
			fmt.Fprintf(out, "  %d=%d", n, rate)
		}
		fmt.Fprintln(out)
	}
	best := summarizeBlocks(out, sizes, rates)
	fmt.Fprintf(out, "Best median: --block %d  (%d threads)\n", best, c.Cores)
}
func summarizeBlocks(out io.Writer, sizes []int, rates map[int][]int64) int {
	best := DefaultBlock
	for _, row := range rates {
		slices.Sort(row)
	}
	fmt.Fprintln(out, " Block     Median/s        Min/s        Max/s    vs 1024")
	for _, n := range sizes {
		row := rates[n]
		fmt.Fprintf(out, "%6d %12d %12d %12d   %+7.1f%%\n", n, row[1], row[0], row[2], 100*(float64(row[1])/float64(rates[DefaultBlock][1])-1))
		if row[1] > rates[best][1] {
			best = n
		}
	}
	return best
}
