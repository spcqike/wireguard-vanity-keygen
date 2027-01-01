package keygen

import (
	"testing"

	"filippo.io/edwards25519"
)

// Compare each cached entry with the unbatched conversion and the original
// sequence of public points, including the final advance to the next block.
func TestPublicOffsets(t *testing.T) {
	step := edwards25519.NewGeneratorPoint()
	step.MultByCofactor(step)
	for _, size := range []int{32, 64, 128, 256, 512, 1024, 2048, 4096} {
		got := walkerOffsets(size)
		if len(got) != size/2+1 {
			t.Fatal(size)
		}
		p := edwards25519.NewIdentityPoint()
		for i := 1; i <= size; i++ {
			p.Add(p, step)
			if i > size/2 && i != size {
				continue
			}
			var want montgomeryPoint
			want.set(p)
			if got[min(i-1, size/2)] != want {
				t.Fatalf("size %d public offset %d", size, i)
			}
		}
	}
}
