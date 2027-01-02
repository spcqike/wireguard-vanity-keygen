# Native CPU benchmarks by release

The rows follow the first parent of each release commit. Rates are median
candidates per second on one Linux x64 VM with four logical CPUs, BMI2
and no ADX. Each percentage compares that row with the preceding row
using `100 * (new median / previous median - 1)`. The numbers include
normal variation on a shared VM. Small changes can be noise.

| Source | Prefix `test` | Change | Regex `^(ike/\|ik3/)` | Change |
|---|---:|---:|---:|---:|
| 8bc503b | 47,759 | — | 48,088 | — |
| fast.1 | 184,003 | +285.3% | 180,970 | +276.3% |
| fast.2 | 5,716,031 | +3006.5% | 3,462,765 | +1813.4% |
| fast.3 | 6,931,213 | +21.3% | 6,908,247 | +99.5% |
| fast.4 | 6,985,012 | +0.8% | 6,886,760 | -0.3% |
| fast.5 | 7,114,199 | +1.8% | 6,759,926 | -1.8% |
| fast.6 | 25,704,025 | +261.3% | 25,447,157 | +276.4% |
| fast.7 | 29,069,280 | +13.1% | 29,074,403 | +14.3% |
| fast.8 | 29,219,264 | +0.5% | 29,199,661 | +0.4% |
| fast.9 | 33,060,546 | +13.1% | 33,288,584 | +14.0% |
| fast.10 | 40,877,920 | +23.6% | 41,112,636 | +23.5% |

## How to read the data

[runs.csv](runs.csv) contains five 2 s runs per pattern and revision, with
three threads and case-insensitive matching. The sequence column records
the actual order. Runs for each revision are grouped together in the CSV.
Alternate the order of the patterns between rounds. The starting revision
and direction also vary. Every measurement runs in a fresh process.
The benchmark driver prints only the number of candidates per second.

The starting point is axllent commit `8bc503b`. Use Go 1.25.14 on Linux
with the same driver and the module dependencies of each revision.
For a single measurement from the module root, run

```sh
CGO_ENABLED=0 GOAMD64=v1 go build -mod=readonly -trimpath -buildvcs=false -o /tmp/wg-rate benchmarks/native/testdata/measure.go
/tmp/wg-rate prefix
/tmp/wg-rate regex
```

To test the original commit, copy the driver to a temporary directory
first and pass its absolute path to the same build command from that
checkout. Use the same CPU allocation for each process. The driver
calls the revision's own CalculateSpeed method. At the starting point
and in fast.1 this counts attempts over a nominal two seconds. From
fast.2 the benchmark uses the search loop and elapsed time with a
default block of 1,024 for both patterns. This difference is included
in the delta for fast.2. None of the runs time JSON output or recovery.
Percentages describe a full revision, not the isolated cost of each line.

## Additional workloads

[multi.csv](multi.csv) measures 24 explicit prefixes in fast.4 and fast.5.
Build `testdata/measure24.go` from this directory as above and run it
without arguments. The driver supplies the same list to both versions.
This measures lookups independently of CLI parsing and expansion.

The fast.6 merge brings in upstream develop at `32c94e0`, which has
the same files as v1.1.0. Its reference in this table is fast.5.
This row includes the upstream generator improvement.

The release CSVs through fast.10 contain selected earlier native measurements. These
are separate comparisons between adjacent versions using the shipped
programs with three threads and the same block size within each pair.
In those files `expand24` is the joint search for the prefixes of
`^(Ik[e3]|St[a4]n|Jul[i1][a4])[HPM]/` using `--expand`.
For a single run, use `./wg-vanity --benchmark -t 3 --block 4096 --expand '^(Ik[e3]|St[a4]n|Jul[i1][a4])[HPM]/'`.
For the other patterns omit `--expand` and use the pattern and block
from the CSV. Each run lasts two seconds.

- [release-7.csv](release-7.csv) compares fast.6 with fast.7 on Linux.
- [release-8.csv](release-8.csv) compares fast.7 with fast.8 on Linux.
- [release-9.csv](release-9.csv) compares fast.8 with fast.9 on Linux and Windows x64 under Wine on the same VM.
- [release-10.csv](release-10.csv) compares fast.9 with fast.10 on Linux and Windows x64 under Wine on the same VM.
- [release-11.csv](release-11.csv) compares fast.10 with fast.11 on Linux and Windows x64 under Wine on the same VM. This file includes 1, 3 and 4 threads. Each pair uses the thread count and block size shown in the CSV. Order alternates each round. The three ordinary prefixes use three rounds. Other searches use five. The VM exposes AVX2 and BMI2 without ADX. Results depend on the machine. To compare the original scalar backend directly within fast.11, repeat a test with `--scalar`.
- [release-12.csv](release-12.csv) compares the actual fast.11 and fast.12 executables on the same AVX2-only VM. Each sample ran for two seconds. Order alternated between rounds. Three threads at block 4096 used five rounds. The other cases used three. These numbers do not measure IFMA. To run the local comparison on a suitable x64 CPU, use `./wg-vanity --benchmark-simd -t 3 --block 4096 '^(ike/|ik3/)'`. The integrated comparison uses two paths in one binary, with 250 ms warmup before each two-second sample.
- [release-13.csv](release-13.csv) compares checksummed fast.11, fast.12 and fast.13 executables on the same AVX2 VM. For three threads and block 4096 the six orders are ABC, CBA, BCA, ACB, CAB and BAC, with A, B and C in release order. Additional Linux cases use rounds 1, 3 and 5. Each program runs for two seconds per case. The Windows builds run under Wine. These numbers include the new group filter for eligible searches. The eight-lane IFMA code was checked for correctness under emulation. Its hardware throughput remains unmeasured.
