// Package main is the main package for the WireGuard Vanity Key Generator application.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/axllent/wireguard-vanity-keygen/keygen"
	"github.com/spf13/pflag"
)

var (
	options    keygen.Options
	appVersion = "dev"
)

func main() {

	flag := pflag.NewFlagSet(os.Args[0], pflag.ExitOnError)
	// Leave one CPU free by default, but allow an explicit -t to use all CPUs.
	maxThreads := runtime.NumCPU()
	options.Cores = max(1, maxThreads-1)

	// set the default help
	flag.Usage = func() {
		fmt.Printf("WireGuard Vanity Key Generator (%s)\n\n", appVersion)
		// fmt.Printf("Version: %s\n\n", appVersion)
		fmt.Printf("Usage: %s [OPTIONS] <SEARCH> [<SEARCH>...]\n\n", os.Args[0])
		fmt.Println("Options:")
		flag.SortFlags = false
		flag.PrintDefaults()
		fmt.Println()
		fmt.Println("https://github.com/axllent/wireguard-vanity-keygen")
		fmt.Println()
		os.Exit(0)
	}

	var summary, showVersion, noEstimate, benchmark, blocks bool
	var jsonFile string
	flag.BoolVarP(&summary, "summary", "s", false, "print results when all are found (default false)")
	flag.BoolVarP(&options.CaseSensitive, "case-sensitive", "c", false, "case sensitive match (default false)")
	flag.BoolVar(&blocks, "benchmark-blocks", false, "compare CPU blocks 64 to 4096, 3 rounds of 1 s (default search: test)")
	flag.IntVar(&options.BlockSize, "block", 0, "CPU block size (64,128,256,512,1024,2048,4096 or 0 for automatic)")
	flag.BoolVar(&benchmark, "benchmark", false, "measure each search for two seconds and discard all results (default: vpn test wolke)")
	flag.BoolVar(&noEstimate, "no-estimate", false, "start searching immediately without the two-second speed estimate")
	flag.IntVarP(&options.Threads, "threads", "t", options.Cores, "threads")
	flag.IntVarP(&options.LimitResults, "limit", "l", 1, "limit results to n (exists after)")
	flag.StringVarP(&options.Timeout, "timeout", "T", "", "quit after n minutes (allowed suffixes: s/m/h) (default \"\")")
	flag.StringVarP(&jsonFile, "json", "j", "", "write key pairs only to a new JSON file")
	flag.BoolVarP(&showVersion, "version", "v", false, "show app version")

	flag.Parse(os.Args[1:])
	args := flag.Args()

	if showVersion {
		fmt.Printf("Version: %s\n", appVersion)
		return
	}

	if options.BlockSize != 0 && !keygen.ValidBlock(options.BlockSize) {
		fmt.Fprintln(os.Stderr, "invalid --block, use 0 or a power of two from 64 through 4096")
		os.Exit(2)
	}
	if blocks {
		if benchmark || options.BlockSize != 0 {
			fmt.Fprintln(os.Stderr, "--benchmark-blocks conflicts with --benchmark or --block")
			os.Exit(2)
		}
		benchmark = true
		if len(args) == 0 {
			args = []string{"test"}
		}
	}
	if benchmark {
		if noEstimate || jsonFile != "" || options.Timeout != "" || summary {
			fmt.Fprintln(os.Stderr, "benchmark modes cannot be combined with --no-estimate, --json, --summary or --timeout")
			os.Exit(2)
		}
		if len(args) == 0 {
			args = []string{"vpn", "test", "wolke"}
		}
	}
	if len(args) < 1 {
		flag.Usage()
	}

	if options.Threads < 1 || options.Threads > maxThreads {
		fmt.Fprintf(os.Stderr, "threads must be between 1 and %d\n", maxThreads)
		os.Exit(2)
	}
	options.Cores = options.Threads

	timeout, err := parseTimeout(options.Timeout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid timeout value: %s\n", err)
		os.Exit(2)
	}

	c := keygen.New(options, timeout)

	if !benchmark {
		cs := "insensitive"
		if options.CaseSensitive {
			cs = "sensitive"
		}
		fmt.Printf("Case-%s search, exiting after %d %s\n",
			cs, options.LimitResults, keygen.Plural("result", int64(options.LimitResults)))

	} else if blocks {
		fmt.Printf("CPU block benchmark %s, %d threads, all results discarded.\n", appVersion, options.Cores)
	} else {
		fmt.Printf("CPU benchmark %s, %d threads, 2 s per search. All results discarded.\n", appVersion, options.Cores)
	}
	for _, word := range args {
		word = strings.Trim(word, " ")
		sword := word
		if !keygen.IsRegex(sword) {
			if !keygen.IsValidSearch(sword) {
				fmt.Fprintln(os.Stderr, keygen.InvalidSearchMsg(word))
				os.Exit(2)
			}
			if !options.CaseSensitive {
				sword = strings.ToLower(sword)
			}
			c.WordMap[sword] = &keygen.AtomicCounter{Value: int64(options.LimitResults)}
			if benchmark && !blocks {
				rate, _ := c.CalculateSpeed()
				fmt.Printf("%s  %d keys/s\n", word, rate)
				delete(c.WordMap, sword)
			}
			continue
		}
		errMsg := keygen.IsValidRegex(sword)
		if errMsg != "" {
			fmt.Fprintln(os.Stderr, errMsg)
			os.Exit(2)
		}

		if !noEstimate && !benchmark {
			fmt.Printf("Probability for \"%s\" cannot be calculated as it is a regular expression\n", sword)
		}

		// strip off leading .* as it's implied:
		re := regexp.MustCompile(`^\.\*`)
		sword = re.ReplaceAllLiteralString(sword, "")
		// strip off trailing .* as it's implied:
		re = regexp.MustCompile(`\.\*$`)
		sword = re.ReplaceAllLiteralString(sword, "")

		regex := sword
		if !options.CaseSensitive {
			if !strings.HasPrefix(regex, "(?i)") {
				regex = "(?i)" + regex
			}
		}
		re, err := regexp.Compile(regex)
		if err != nil {
			fmt.Fprintf(os.Stderr, "\n\"%s\" is an invalid regular expression: %v\n", word, err)
			os.Exit(2)
		}
		c.RegexpMap[re] = &keygen.AtomicCounter{Value: int64(options.LimitResults)}
		if benchmark && !blocks {
			rate, _ := c.CalculateSpeed()
			fmt.Printf("%s  %d keys/s\n", word, rate)
			delete(c.RegexpMap, re)
		}
	}
	if blocks {
		c.BenchmarkBlocks(os.Stdout)
	}
	if benchmark {
		return
	}
	var speed time.Duration
	if !noEstimate {
		fmt.Printf("Calculating speed: ")
		var perSecond int64
		perSecond, speed = c.CalculateSpeed()
		fmt.Printf("%s calculations per second using %d CPU %s\n", keygen.NumberFormat(perSecond), options.Cores, keygen.Plural("core", int64(options.Cores)))
	}

	if !noEstimate {
		for word := range c.WordMap {
			probability := keygen.CalculateProbability(word, options.CaseSensitive)
			fmt.Printf("Probability for %q: 1 in %s (approx %s per match)\n", word, keygen.NumberFormat(probability), keygen.HumanizeDuration(speed*time.Duration(probability)))
		}
	}
	if timeout > time.Duration(0) {
		fmt.Printf("\nQuitting after %v, or sooner if all matching keys are found...\n", timeout)
	}

	fmt.Printf("\nPress Ctrl-c to cancel\n\n")

	var results []keygen.Pair
	if !summary && jsonFile == "" {
		c.Find(func(match keygen.Pair) {
			fmt.Printf("private: %s   public: %s\n", match.Private, match.Public)
		})
	} else {
		results = c.CollectToSlice()
		if jsonFile == "" {
			for _, match := range results {
				fmt.Printf("private: %s   public: %s\n", match.Private, match.Public)
			}
		}
	}

	if jsonFile != "" {
		jsonFile = filepath.Clean(jsonFile)
		if results == nil {
			results = []keygen.Pair{}
		}
		data, err := json.MarshalIndent(struct {
			Results []keygen.Pair `json:"results"`
		}{Results: results}, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
			os.Exit(1)
		}
		if err := writeNewKeyFile(jsonFile, data); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing JSON file: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\nResults written to %s\n", jsonFile)
	}
}

// writeNewKeyFile never overwrites an existing file or follows a final symlink.
func writeNewKeyFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// parseTimeout parses the timeout string to a time.Duration. If the input is
// solely digits, minutes is assumed
func parseTimeout(t string) (time.Duration, error) {
	if t == "" {
		return time.Duration(0), nil
	}

	re := regexp.MustCompile(`^[\d\.]+$`)
	if re.MatchString(t) {
		t += "m"
	}
	duration, err := time.ParseDuration(t)
	if err != nil {
		return time.Duration(0), err
	}

	return duration, nil
}
