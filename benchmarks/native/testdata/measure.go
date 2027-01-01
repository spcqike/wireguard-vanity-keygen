// Run from the module root, using the keygen package at the selected commit.
package main

import (
	"fmt"
	"os"
	"regexp"

	"github.com/axllent/wireguard-vanity-keygen/keygen"
)

func main() {
	c := keygen.New(keygen.Options{Cores: 3}, 0)
	counter := &keygen.AtomicCounter{Value: 1 << 60}
	switch os.Args[1] {
	case "prefix":
		c.WordMap["test"] = counter
	case "regex":
		c.RegexpMap[regexp.MustCompile("(?i)^(ike/|ik3/)")] = counter
	default:
		panic("expected prefix or regex")
	}
	rate, _ := c.CalculateSpeed()
	fmt.Println(rate)
}
