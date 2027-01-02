// Package main is the main package for the WireGuard Vanity Key Generator application.
package main

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
	"time"

	"github.com/axllent/wireguard-vanity-keygen/keygen"
	"github.com/spf13/pflag"
)

var appVersion = "dev"

func main() {
	var options keygen.Options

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
	var expand, list, simd bool
	flag.BoolVar(&expand, "expand", false, "search each distinct prefix of an anchored finite regex separately")
	flag.BoolVar(&list, "list-targets", false, "preview targets without generating keys or writing files")
	var jsonFile, resume string
	flag.StringVar(&resume, "resume", "", "resume a JSON file from fast.4 or newer, e.g. --resume keys.json")
	flag.BoolVarP(&summary, "summary", "s", false, "print results when all are found (default false)")
	flag.BoolVarP(&options.CaseSensitive, "case-sensitive", "c", false, "case sensitive match (default false)")
	flag.BoolVar(&simd, "benchmark-simd", false, "compare fast.11 and fast.13 CPU paths, five rounds, block 4096 by default")
	flag.BoolVar(&blocks, "benchmark-blocks", false, "compare CPU blocks 64 to 4096, 3 rounds of 1 s (default search: test)")
	flag.BoolVar(&options.Scalar, "scalar", false, "disable SIMD for comparison with fast.10")
	flag.BoolVar(&options.Fast11, "fast11", false, "use the fast.11 CPU implementation for comparison")
	flag.IntVar(&options.BlockSize, "block", 0, "CPU block size (64,128,256,512,1024,2048,4096 or 0 for automatic)")
	flag.BoolVar(&benchmark, "benchmark", false, "measure each search for two seconds, together with --expand (default: vpn test wolke)")
	flag.BoolVar(&noEstimate, "no-estimate", false, "start searching immediately without the two-second speed estimate")
	flag.IntVarP(&options.Threads, "threads", "t", options.Cores, "threads")
	flag.IntVarP(&options.LimitResults, "limit", "l", 1, "request n results per target")
	flag.StringVarP(&options.Timeout, "timeout", "T", "", "quit after n minutes (allowed suffixes: s/m/h) (default \"\")")
	flag.StringVarP(&jsonFile, "json", "j", "", "create new resumable JSON, save every hit and keep keys off screen")
	flag.BoolVarP(&showVersion, "version", "v", false, "show app version")

	flag.Parse(os.Args[1:])
	args := flag.Args()
	if options.Fast11 && options.Scalar {
		fatal("--fast11 conflicts with --scalar")
	}

	if showVersion {
		fmt.Printf("Version: %s\n", appVersion)
		return
	}

	if simd {
		if benchmark || blocks || options.Fast11 || options.Scalar {
			fatal("--benchmark-simd cannot be combined with --benchmark, --benchmark-blocks, --fast11 or --scalar")
		}
		benchmark = true
		if options.BlockSize == 0 {
			options.BlockSize = 4096
		}
		if options.BlockSize < 512 {
			fatal("--benchmark-simd needs a block of at least 512")
		}
		if len(args) == 0 {
			args = []string{"test"}
		}
	}
	if list && (benchmark || blocks || resume != "" || jsonFile != "") {
		fatal("--list-targets cannot be combined with file or benchmark options")
	}
	var store *checkpoint
	var state progress
	if resume != "" {
		if expand || jsonFile != "" || benchmark || blocks || len(args) > 0 || flag.Changed("limit") || flag.Changed("case-sensitive") {
			fatal("use --resume FILE without --expand, -j, search terms, -l, -c or benchmarks")
		}
		jsonFile = resume
		var err error
		store, err = openCheckpoint(jsonFile)
		if err != nil {
			fatal(err)
		}
		defer store.lock.Close()
		if err := store.load(&state); err != nil {
			fatal(err)
		}
		args = state.Patterns
		options.LimitResults = state.Limit
		options.CaseSensitive = state.Exact
		if !flag.Changed("block") {
			options.BlockSize = state.Block
		}
		if !flag.Changed("threads") {
			options.Threads = min(state.Threads, maxThreads)
		}
	}
	if options.LimitResults < 1 {
		fatal("limit must be positive")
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
	if err == nil && timeout < 0 {
		fatal("timeout must not be negative")
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid timeout value: %s\n", err)
		os.Exit(2)
	}

	c := keygen.New(options, timeout)

	if benchmark && !blocks && !expand && !simd {
		fmt.Printf("CPU benchmark %s, %d threads, 2 s per search. All results discarded.\n", appVersion, options.Cores)
		for _, arg := range args {
			trial := keygen.New(options, 0)
			if _, err := configure(trial, []string{arg}, false); err != nil {
				fatal(err)
			}
			rate, _ := trial.CalculateSpeed()
			fmt.Printf("%s  %d keys/s  [%s]\n", arg, rate, trial.Backend())
		}
		return
	}
	targets, err := configure(c, args, expand)
	if err != nil {
		fatal(err)
	}
	if list {
		for _, t := range targets {
			fmt.Println(t.name)
		}
		fmt.Printf("%d targets, %d per target\n", len(targets), options.LimitResults)
		return
	}
	if benchmark {
		fmt.Printf("CPU benchmark %s, %d threads, %d targets together. All results discarded.\n", appVersion, options.Cores, len(targets))
		if simd {
			c.BenchmarkSIMD(os.Stdout)
		} else if blocks {
			c.BenchmarkBlocks(os.Stdout)
		} else {
			rate, _ := c.CalculateSpeed()
			fmt.Printf("%d keys/s  [%s]\n", rate, c.Backend())
		}
		return
	}
	cs := "insensitive"
	if options.CaseSensitive {
		cs = "sensitive"
	}
	fmt.Printf("Case-%s search, %d targets, %d %s per target\n", cs, len(targets), options.LimitResults, keygen.Plural("result", int64(options.LimitResults)))
	if resume != "" {
		if err := state.restore(targets); err != nil {
			fatal(err)
		}
		if state.complete() {
			fmt.Println("All requested results already saved.")
			return
		}
	} else {
		state = newProgress(options, targets)
		if jsonFile != "" {
			store, err = openCheckpoint(jsonFile)
			if err != nil {
				fatal(err)
			}
			defer store.lock.Close()
		}
	}
	state.Threads = options.Cores
	state.Block = options.BlockSize
	if store != nil {
		state.Status = "running"
		if err := store.save(&state); err != nil {
			fatal(err)
		}
		fmt.Printf("Saving each hit to %s. Resume with --resume \"%s\"\n", jsonFile, jsonFile)
	}
	if !noEstimate {
		fmt.Printf("Calculating speed: ")
		perSecond, _ := c.CalculateSpeed()
		fmt.Printf("%s calculations per second using %d CPU %s\n", keygen.NumberFormat(perSecond), options.Cores, keygen.Plural("core", int64(options.Cores)))
		for _, t := range targets {
			word := t.name
			if keygen.IsRegex(word) || t.counter.Get() <= 0 {
				continue
			}
			probability := keygen.CalculateProbability(word, options.CaseSensitive)
			estimate := keygen.EstimateDuration(probability, perSecond)
			if probability == 1<<63-1 || estimate == time.Duration(1<<63-1) {
				fmt.Printf("Estimate for %q exceeds supported range\n", word)
				continue
			}
			fmt.Printf("Probability for %q: 1 in %s (approx %s per match)\n", word, keygen.NumberFormat(probability), keygen.HumanizeDuration(estimate))
		}
	}
	if timeout > time.Duration(0) {
		fmt.Printf("\nQuitting after %v, or sooner if all matching keys are found...\n", timeout)
	}

	fmt.Println("Press Ctrl+C to stop.")
	if err := runSearch(c, targets, &state, store, summary); err != nil {
		fatal(err)
	}
}

func fatal(v any) { fmt.Fprintln(os.Stderr, "Error:", v); os.Exit(1) }

// writeNewKeyFile never overwrites an existing file or follows a final symlink.
func writeNewKeyFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	if writeErr == nil {
		writeErr = f.Sync()
	}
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
