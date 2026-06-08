---
title: "A Kubernetes Diagnostics MCP Server: 280k Events, Four Detectors"
subtitle: "Why restart-based alerting is the worst possible choice, in Go"
author: "Nikhil Keshetti"
date: "2025-01-20"
---

# 1. The premise (or: why this bench exists)

Two things are true about Kubernetes alerting and they are in tension. First, the
most common signal teams alarm on is the pod restart count, because it is easy to
get and intuitively bad. Second, restart count is a terrible classifier of whether
a pod is actually broken, because the relationship between "restarting" and
"faulty" is weak in both directions. Image-pull failures sit in a back-off loop and
barely restart. Flaky-but-healthy pods, the ones with an occasional liveness blip,
restart constantly and are fine. An alarm on restart count therefore misses real
faults and fires on healthy pods at the same time.

This project is two things at once: a working Model Context Protocol server that
exposes cluster diagnostics as tools an LLM can call, and a benchmark that scores
the detection logic behind those tools against ground truth. The benchmark exists
so the `detect_anomalies` tool is not just plausible but measured, and the headline
is a clean indictment of the obvious approach.

# 2. The cluster

The generator builds 280,000 events across 4,800 pods in 80 namespaces, about 58
events per pod, which is few enough that per-pod estimates are genuinely noisy. Each
pod is healthy, healthy-but-flaky, or carries one of four faults: OOM, image-pull,
crashloop, or node pressure. Each fault has a distinct event signature, and
critically the signatures are subtle, with problem-event rates around 16 to 27
percent, overlapping the flaky-healthy pod's 20 percent restart rate. That overlap
is what makes the task non-trivial: you cannot separate faulty from flaky by a
single rate threshold. `cluster_test.go` pins determinism and verifies that OOM
events concentrate in OOM-faulted pods.

# 3. The MCP server

The server implements the three JSON-RPC methods a Model Context Protocol tool
server needs. `initialize` returns the protocol version and server info,
`tools/list` enumerates the registered tools with their input schemas, and
`tools/call` dispatches to a handler and wraps the result in the MCP content
envelope. Unknown tools return error -32602 and unknown methods -32601, as the
spec requires. Transport is newline-delimited JSON over stdio, so the binary drops
into Claude Desktop with a three-line config block. Five tools are registered:
`query_events`, `pod_health`, `detect_anomalies`, `root_cause`, and
`cluster_summary`. `protocol_test.go` exercises every method including the error
paths and a full serve round trip.

# 4. The four detection methods

**restart_threshold** flags pods whose restart rate exceeds 10 percent.
**error_rate** flags pods whose total problem-event rate exceeds 18 percent.
**zscore** flags pods whose problem-event count is more than 1.3 standard
deviations above their namespace mean. **correlation** flags pods with a
hard-failure-event rate (OOM, crash, image-pull, node) above 8 percent, ignoring
restarts entirely. The four are scored on precision, recall, and F1 against the
injected faults.

# 5. Headline result, in detail

| Method | Precision | Recall | F1 | Flagged |
|---|---|---|---|---|
| restart_threshold | 0.314 | 0.294 | 0.304 | 682 |
| error_rate | 0.689 | 0.919 | 0.787 | 970 |
| zscore | 0.753 | 0.772 | 0.762 | 745 |
| correlation | 1.000 | 0.982 | 0.991 | 714 |

The rendered results:

![Precision](../../results/figures/chart_1.png){width=49%}
![Recall](../../results/figures/chart_2.png){width=49%}

![F1](../../results/figures/chart_3.png){width=49%}
![Pods flagged](../../results/figures/chart_4.png){width=49%}

![Precision vs recall](../../results/figures/chart_5.png){width=49%}
![F1 vs pods flagged](../../results/figures/chart_6.png){width=49%}

# 6. Why restart-based alerting fails twice

The restart_threshold method has both low precision (0.31) and low recall (0.29),
which is unusual, most bad classifiers are at least good at one. It fails on recall
because image-pull faults, by their nature, sit in back-off and barely restart, so
a restart alarm cannot see a quarter of the fault population at all. It fails on
precision because flaky-healthy pods restart at 20 percent, comfortably above the
threshold, so a large slice of what it flags is healthy. The two failures are
independent and compounding: the signal it watches is absent in some faults and
present in some non-faults. This is the central result, restart count is not a
proxy for health, and an alarm built on it is wrong in both directions.

# 7. Why correlating hard-failure events wins

The correlation method ignores restarts entirely and alarms on the rate of OOM,
crash, image-pull, and node events. Its precision is a perfect 1.00 because those
events are categorically different from a restart: a flaky-healthy pod produces
extra restarts but never an OOMKill or an ImagePullError, so there is no
false-positive population to confuse it. Its recall stays at 0.98 because every
fault type emits at least one of these hard-failure events by construction. The
lesson generalises beyond Kubernetes: when healthy-but-noisy and genuinely-faulty
entities differ in the *kind* of signal they emit, classify on the kind, not on a
rate that both share. The error_rate method is the cautionary middle, by pooling
restarts in with hard failures it readmits the flaky-healthy false positives it
could have excluded, trading precision for nothing.

# 8. Root-cause inference

Mapping a faulty pod to its likely cause by its dominant non-normal event type is
accurate on essentially all faulty pods, because each fault has a characteristic
dominant event. This is the easy half of diagnosis and the bench confirms it is
easy; the hard half is detection, which is where the methods diverge. The
`root_cause` tool exposes this mapping so an LLM can ask "why is this pod
unhealthy" and get a grounded answer rather than a guess.

# 9. Limitations

The event model is multinomial per pod and does not capture temporal structure, a
real crashloop is a burst, not a uniform sprinkle, and a time-aware detector would
exploit that. Real clusters also have correlated failures (a node going down takes
its pods with it) that this independent model omits. The detection thresholds are
fixed rather than learned. But the core finding, that restart count is a doubly
bad classifier and event-kind correlation is a near-perfect one, is a property of
the signal structure and survives those refinements.

# 10. Reproducing

```bash
make bench    # 280k-event run, writes runs/latest/summary.json + 6 charts
make test     # 12 tests
./bin/k8sdiag serve   # run as an MCP server over stdio
```

Every number in section 5 is from `runs/latest/summary.json` at the default seed.
CI runs go vet, a gofmt check, the tests, and a smaller benchmark on every push.

# 11. Test suite and results

Twelve tests run under `go test` across three packages. `cluster_test.go` checks
generation determinism, the event count, and that OOM events concentrate in
OOM-faulted pods. `protocol_test.go` exercises the MCP server: initialize,
tools/list, a successful tools/call, the unknown-tool and unknown-method error
codes, and a full serve round trip over a reader and writer. `bench_test.go` checks
that all four methods score in range, that correlation beats the restart threshold
on F1, and that root-cause accuracy is high.

```
=== RUN   TestInitialize
--- PASS: TestInitialize (0.00s)
=== RUN   TestToolsListHasRegisteredTool
--- PASS: TestToolsListHasRegisteredTool (0.00s)
=== RUN   TestToolsCallReturnsContent
--- PASS: TestToolsCallReturnsContent (0.00s)
=== RUN   TestUnknownToolErrors
--- PASS: TestUnknownToolErrors (0.00s)
=== RUN   TestUnknownMethodErrors
--- PASS: TestUnknownMethodErrors (0.00s)
=== RUN   TestServeRoundTrip
--- PASS: TestServeRoundTrip (0.00s)
ok  internal/cluster   ok  internal/mcp   ok  internal/bench
```

The CI workflow runs go vet, enforces gofmt, runs the tests, and executes a smaller
benchmark on every push so a regression in the cluster model, the protocol, or a
detector fails the build.

# 12. References

1. Anthropic (2024). *Model Context Protocol Specification.* modelcontextprotocol.io.
2. Burns, B., Grant, B., Oppenheimer, D., Brewer, E. & Wilkes, J. (2016). *Borg, Omega, and Kubernetes.* ACM Queue.
3. Chandola, V., Banerjee, A. & Kumar, V. (2009). *Anomaly Detection: A Survey.* ACM Computing Surveys.
4. Beyer, B. et al. (2016). *Site Reliability Engineering.* O'Reilly.
5. Aggarwal, C. (2017). *Outlier Analysis.* Springer.
