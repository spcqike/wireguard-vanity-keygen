package keygen

import "testing"

func TestProbabilityExamples(t *testing.T) {
	for _, test := range []struct {
		word      string
		sensitive bool
		want      int64
	}{
		{"vpn", false, 32768},
		{"test", false, 1048576},
		{"wolke", false, 33554432},
		{"wolke", true, 1073741824},
		{"aB9+/", false, 32 * 32 * 64 * 64 * 64},
	} {
		if got := CalculateProbability(test.word, test.sensitive); got != test.want {
			t.Errorf("CalculateProbability(%q, %t) = %d, want %d", test.word, test.sensitive, got, test.want)
		}
	}
}
