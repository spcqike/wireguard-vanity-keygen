package main

import (
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"time"

	"github.com/axllent/wireguard-vanity-keygen/gpu"
	"github.com/axllent/wireguard-vanity-keygen/keygen"
)

type measurement struct {
	Mode    string  `json:"mode"`
	Threads int     `json:"threads"`
	Prefix  string  `json:"prefix"`
	Round   int     `json:"round"`
	Rate    float64 `json:"keys_per_s"`
	CPUrate float64 `json:"cpu_per_s"`
	GPUrate float64 `json:"gpu_per_s"`
	keygen.Stats
}
type benchmarkReport struct {
	Version       string             `json:"version"`
	Platform      string             `json:"platform"`
	LogicalCPUs   int                `json:"logical_cpus"`
	Started       time.Time          `json:"start_utc"`
	Adapter       *gpu.Info          `json:"adapter,omitempty"`
	SetupMS       int64              `json:"gpu_setup_and_selftest_ms"`
	Batch         int                `json:"batch"`
	SampleSeconds float64            `json:"sample_seconds"`
	Warmup        []measurement      `json:"warmup"`
	Runs          []measurement      `json:"runs"`
	Median        map[string]float64 `json:"median_keys_per_s"`
	HybridFactor  float64            `json:"hybrid_over_cpu,omitempty"`
}

func benchmark(mode string, cores int, backend *gpu.Backend, setup time.Duration, d time.Duration, path string) error {
	r := benchmarkReport{Version: appVersion, Platform: runtime.GOOS + "/" + runtime.GOARCH, LogicalCPUs: runtime.NumCPU(),
		Started: time.Now().UTC(), SetupMS: setup.Milliseconds(), SampleSeconds: d.Seconds(), Median: map[string]float64{}}
	if backend != nil {
		r.Adapter = &backend.Info
		r.Batch = backend.BatchSize()
	}
	modes := []string{mode}
	if mode == "hybrid" {
		modes = []string{"cpu", "gpu", "hybrid"}
	}
	run := func(m, word string, round int, duration time.Duration) (measurement, error) {
		n, g := resources(m, cores, backend)
		s, err := keygen.Measure(n, g, word, duration)
		if err != nil {
			return measurement{}, err
		}
		return measurement{m, n, word, round, s.Rate(), float64(s.CPU) / s.Elapsed, float64(s.GPU) / s.Elapsed, s}, nil
	}
	fmt.Printf("Benchmark, CPU threads: %d, GPU batch: %d. Test keys are discarded.\n", cores, r.Batch)
	for _, m := range modes {
		sample, err := run(m, "vpn", 0, 500*time.Millisecond)
		if err != nil {
			return err
		}
		r.Warmup = append(r.Warmup, sample)
	}
	fmt.Printf("%-7s %-7s %12s %12s %12s %9s\n", "Mode", "Prefix", "CPU/s", "GPU/s", "Total/s", "seconds")
	for i, word := range []string{"vpn", "test", "wolke"} {
		for j := range modes {
			m := modes[(i+j)%len(modes)]
			sample, err := run(m, word, i+1, d)
			if err != nil {
				return err
			}
			r.Runs = append(r.Runs, sample)
			fmt.Printf("%-7s %-7s %12.0f %12.0f %12.0f %9.3f\n", m, word, sample.CPUrate, sample.GPUrate, sample.Rate, sample.Elapsed)
		}
	}
	for _, m := range modes {
		var rates []float64
		for _, s := range r.Runs {
			if s.Mode == m {
				rates = append(rates, s.Rate)
			}
		}
		slices.Sort(rates)
		r.Median[m] = rates[1]
		fmt.Printf("%-7s median %10.0f keys/s (%.0f .. %.0f)\n", m, rates[1], rates[0], rates[2])
	}
	if mode == "hybrid" && r.Median["cpu"] > 0 {
		r.HybridFactor = r.Median["hybrid"] / r.Median["cpu"]
		fmt.Printf("Hybrid vs. CPU (%d threads): %.3fx (%+.1f%%)\n", cores, r.HybridFactor, 100*(r.HybridFactor-1))
	}
	if path != "" {
		data, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return err
		}
		if err = writeNewKeyFile(path, data); err != nil {
			return fmt.Errorf("saving benchmark: %w", err)
		}
		fmt.Printf("Benchmark report (no keys): %s\n", path)
	}
	return nil
}

func resources(mode string, threads int, backend *gpu.Backend) (int, keygen.Accelerator) {
	switch mode {
	case "cpu":
		return threads, nil
	case "gpu":
		return 0, backend
	default:
		return threads, backend
	}
}
