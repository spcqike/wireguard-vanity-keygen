package keygen

import (
	"regexp"
	"testing"
)

func BenchmarkIke(b *testing.B) {
	c := New(Options{Cores: 1, BlockSize: 4096}, 0)
	c.RegexpMap[regexp.MustCompile("(?i)^(ike/|ik3/)")] = &AtomicCounter{Value: 1 << 60}
	s := c.search()
	s.run(4096, func(Pair) {})
	var n int64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		n += int64(s.run(4096, func(Pair) {}))
	}
	b.ReportMetric(float64(n)/b.Elapsed().Seconds(), "keys/s")
}
