// Feed both versions the same 24 explicit prefixes, independent of CLI expansion.
package main

import (
	"fmt"

	"github.com/axllent/wireguard-vanity-keygen/keygen"
)

func main() {
	c := keygen.New(keygen.Options{Cores: 3}, 0)
	for _, stem := range []string{"ike", "ik3", "stan", "st4n", "julia", "juli4", "jul1a", "jul14"} {
		for _, letter := range []string{"h", "p", "m"} {
			c.WordMap[stem+letter+"/"] = &keygen.AtomicCounter{Value: 1 << 60}
		}
	}
	rate, _ := c.CalculateSpeed()
	fmt.Println(rate)
}
