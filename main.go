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

	"github.com/axllent/wireguard-vanity-keygen/gpu"
	"github.com/axllent/wireguard-vanity-keygen/keygen"
	"github.com/spf13/pflag"
)

var (
	options    keygen.Options
	appVersion = "dev"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run() error {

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

	var summary, showVersion, noEstimate bool
	var jsonFile, mode, report string
	var list, bench bool
	var index, batch int
	var sample time.Duration
	flag.StringVar(&mode, "device", "cpu", "cpu, gpu or hybrid (benchmark default: compare all three)")
	flag.BoolVar(&list, "list-gpus", false, "list local Vulkan adapters and exit")
	flag.IntVar(&index, "gpu-index", -1, "adapter number from --list-gpus (default prefers integrated GPU)")
	flag.IntVar(&batch, "batch", 4096, "GPU packet size (64 to 4096, multiple of 64)")
	flag.BoolVar(&bench, "benchmark", false, "three timed rounds, no key output")
	flag.DurationVar(&sample, "sample", 3*time.Second, "benchmark duration per mode and round (250ms to 1m)")
	flag.StringVar(&report, "report", "", "write benchmark data only to a new JSON file")
	flag.BoolVarP(&summary, "summary", "s", false, "print results when all are found (default false)")
	flag.BoolVarP(&options.CaseSensitive, "case-sensitive", "c", false, "case sensitive match (default false)")
	flag.BoolVar(&noEstimate, "no-estimate", false, "start searching immediately without the two-second speed estimate")
	flag.IntVarP(&options.Threads, "threads", "t", options.Cores, "threads")
	flag.IntVarP(&options.LimitResults, "limit", "l", 1, "stop after n results per search term")
	flag.StringVarP(&options.Timeout, "timeout", "T", "", "quit after n minutes (allowed suffixes: s/m/h) (default \"\")")
	flag.StringVarP(&jsonFile, "json", "j", "", "write key pairs only to a new JSON file")
	flag.BoolVarP(&showVersion, "version", "v", false, "show app version")

	flag.Parse(os.Args[1:])
	args := flag.Args()

	if showVersion {
		fmt.Printf("Version: %s\n", appVersion)
		return nil
	}
	if list {
		devices, err := gpu.List()
		if err != nil {
			return err
		}
		for _, d := range devices {
			fmt.Printf("[%d] %s (%s, Vulkan) %s\n", d.Index, d.Name, d.Type, d.Driver)
		}
		return nil
	}
	if bench && !flag.Changed("device") {
		mode = "hybrid"
	}
	if mode != "cpu" && mode != "gpu" && mode != "hybrid" {
		return fmt.Errorf("choose --device cpu, gpu or hybrid")
	}
	if bench && (len(args) > 0 || jsonFile != "" || options.Timeout != "" || summary || options.CaseSensitive || flag.Changed("limit")) {
		return fmt.Errorf("benchmark uses fixed test prefixes and --report for measurements, no search flags or key files")
	}
	if !bench && (report != "" || flag.Changed("sample")) {
		return fmt.Errorf("--report and --sample require --benchmark")
	}
	if bench && (sample < 250*time.Millisecond || sample > time.Minute) {
		return fmt.Errorf("sample must be 250ms to 1m")
	}
	if report != "" {
		if _, err := os.Lstat(report); err == nil {
			return fmt.Errorf("report exists, choose a new file name")
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if options.LimitResults < 1 {
		return fmt.Errorf("limit must be positive")
	}
	if !bench && len(args) < 1 {
		flag.Usage()
	}

	if options.Threads < 1 || options.Threads > maxThreads {
		return fmt.Errorf("threads must be between 1 and %d", maxThreads)
	}
	options.Cores = options.Threads

	timeout, err := parseTimeout(options.Timeout)
	if err != nil || timeout < 0 {
		return fmt.Errorf("invalid timeout %q", options.Timeout)
	}

	var backend *gpu.Backend
	var setup time.Duration
	if mode != "cpu" {
		fmt.Println("Experimental Vulkan mode: private key material is processed by the local GPU driver.")
		start := time.Now()
		backend, err = gpu.Open(index, batch)
		if err != nil {
			return err
		}
		defer backend.Close()
		info := backend.Info
		fmt.Printf("Vulkan [%d] %s (%s), batch %d\n", info.Index, info.Name, info.Type, batch)
		if info.Type == "CPU" {
			fmt.Println("Warning: software adapter; this does not measure hardware GPU performance.")
		}
		if err = keygen.SelfTest(backend); err != nil {
			return err
		}
		setup = time.Since(start)
		fmt.Printf("Verified all %d public keys against Go X25519 (setup and self-test %.3fs)\n", batch, setup.Seconds())
	}
	if bench {
		return benchmark(mode, options.Cores, backend, setup, sample, report)
	}
	cores, accelerator := resources(mode, options.Cores, backend)
	options.Cores = cores
	c := keygen.New(options, timeout)
	var speed time.Duration
	if !noEstimate {
		s, err := keygen.Measure(cores, accelerator, "vpn", 2*time.Second)
		if err != nil {
			return err
		}
		if s.Rate() <= 0 {
			return fmt.Errorf("no completed attempts")
		}
		speed = time.Duration(float64(time.Second) / s.Rate())
		fmt.Printf("%s, %d CPU threads: %.0f calculations/s (CPU %.0f/s, GPU %.0f/s)\n", mode, cores, s.Rate(), float64(s.CPU)/s.Elapsed, float64(s.GPU)/s.Elapsed)
	}

	cs := "insensitive"
	if options.CaseSensitive {
		cs = "sensitive"
	}
	fmt.Printf("Case-%s search, exiting after %d %s\n",
		cs, options.LimitResults, keygen.Plural("result", int64(options.LimitResults)))

	for _, word := range args {
		word = strings.Trim(word, " ")
		if word == "" {
			return fmt.Errorf("empty prefix")
		}
		sword := word
		if !keygen.IsRegex(sword) {
			if !keygen.IsValidSearch(sword) {
				fmt.Fprintln(os.Stderr, keygen.InvalidSearchMsg(word))
				return fmt.Errorf("invalid options")
			}
			if !options.CaseSensitive {
				sword = strings.ToLower(sword)
			}
			c.WordMap[sword] = &keygen.AtomicCounter{Value: int64(options.LimitResults)}
			if noEstimate {
				continue
			}
			probability := keygen.CalculateProbability(sword, options.CaseSensitive)
			if len(sword) > 10 || probability <= 0 || int64(speed) > (1<<63-1)/probability {
				fmt.Printf("Very long search for %q, time estimate unavailable.\n", word)
				continue
			}
			estimate64 := int64(speed) * probability
			estimate := time.Duration(estimate64)

			fmt.Printf("Probability for \"%s\": 1 in %s (approx %s per match)\n",
				word, keygen.NumberFormat(probability), keygen.HumanizeDuration(estimate))
			continue
		}

		errMsg := keygen.IsValidRegex(sword)
		if errMsg != "" {
			fmt.Fprintln(os.Stderr, errMsg)
			return fmt.Errorf("invalid options")
		}

		if !noEstimate {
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
			return fmt.Errorf("invalid options")
		}
		c.RegexpMap[re] = &keygen.AtomicCounter{Value: int64(options.LimitResults)}
	}

	if timeout > time.Duration(0) {
		fmt.Printf("\nQuitting after %v, or sooner if all matching keys are found...\n", timeout)
	}

	fmt.Printf("\nPress Ctrl-c to cancel\n\n")

	var results []keygen.Pair
	show := func(p keygen.Pair) { fmt.Printf("private: %s   public: %s\n", p.Private, p.Public) }
	receive := show
	if summary || jsonFile != "" {
		receive = func(p keygen.Pair) { results = append(results, p) }
	}
	st, err := c.Run(accelerator, receive, false)
	if err != nil {
		return err
	}
	if st.TimedOut {
		fmt.Printf("Timed out after %v\n", timeout)
	}
	if summary && jsonFile == "" {
		for _, p := range results {
			show(p)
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
			return fmt.Errorf("encoding results: %w", err)
		}
		if err := writeNewKeyFile(jsonFile, data); err != nil {
			return fmt.Errorf("writing results: %w", err)
		}
		fmt.Printf("\nResults written to %s\n", jsonFile)
	}
	return nil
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
