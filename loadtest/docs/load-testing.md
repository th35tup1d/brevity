\## Baseline rate selection

### Method
Before the baseline, I ran a short probe to find the rate at which the redirect
path starts to degrade. Each step was a 30-second constant-arrival-rate run
(k6 `constant-arrival-rate`), with Redis preloaded and Kafka lag drained to 0
beforehand. Redirects were spread across 100,000 seeded short codes with a
skewed distribution (a small set of popular codes gets most of the traffic).

### Probe results

| Target rate | Actual rps | p50 (ms) | p95 (ms) | p99 (ms) | Failed | Dropped iterations |
|---|---|---|---|---|---|---|
| 500 | 500 | 1.84 | 2.42 | 3.67 | 0 | 0 |
| 1,000 | 1,000 | 1.69 | 2.60 | 3.94 | 0 | 0 |
| 2,000 | 2,000 | 1.45 | 4.42 | 20.86 | 0 | 0 |
| 4,000 | 3,993 | 2.22 | 9.58 | 20.77 | 0 | 178 |

### Observations
- Latency is flat from 500 to 1,000 req/s.
- At 2,000 req/s p95 is still low, but p99 rises about 5x compared with 1,000 req/s.
- At 4,000 req/s p95 more than doubles again and k6 drops 178 iterations,
  meaning the target rate could not be sustained.
- k6 runs on the same machine as the system under test, so the 4,000 req/s
  limit may partly reflect CPU contention in this setup rather than Brevity's
  own ceiling. [Add what `docker stats` showed during the 4,000 req/s step.]

### Chosen baseline rate: 2,000 req/s
2,000 req/s is the highest probed rate with zero dropped iterations and zero
failed requests, and it is about half the rate at which drops began. It is
already sensitive enough that p99 shows changes, which makes it useful for
before/after comparisons. All baseline repeats and all later comparisons use
this same rate.

### Test environment
- Machine: AMD Ryzen 5 3400G, 4 cores/8 threads, 6 GB RAM; Windows 11 with WSL2 (8 logical processors, 2.8 GiB RAM: default limits, no .wslconfig)
- Container limits: none (all containers share WSL2 resources).
- Load generator: k6 in Docker on the same host
- Data: 100,000 seeded URLs, Redis preloaded, cache warm
- Rate limiter: not applied to the redirect route (applies to the create endpoint only).
- Code version: commit 3d96abc

### Limitations
Single machine; the load generator shares CPU with the application, Postgres,
Redis, and Kafka. Absolute numbers are specific to this setup and should be
compared only against other runs in this document.

### Results

Run	            Change	Rate	    p50	    p95	                  p99	                    Error rate
001 baseline	none	2,000 req/s	1.03	1.80 (1.70 to 1.88)	  4.03 (3.43 to 4.48)	    0%

### Cache On vs Cache Off
Config	                       p50	    p95	    p99	    Failed	Dropped
Cache on (baseline median)	   1.03	    1.80	4.03	0	    0
Cache off (median of r1 to r3) 1.30	    2.64	5.74	0	    0
Difference	                   +26%	    +47%	+42%

### Finding Bottleneck
The rules:
T = 20 ms (p99 must stay under this)
failed requests under 1%
dropped_iterations = 0
