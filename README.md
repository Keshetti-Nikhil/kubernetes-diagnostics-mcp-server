# kubernetes-diagnostics-mcp-server

![go](https://img.shields.io/badge/Go-1.23+-00ADD8)
![mcp](https://img.shields.io/badge/protocol-MCP-7B2CBF)
![tests](https://img.shields.io/badge/tests-12_passing-brightgreen)
![vet](https://img.shields.io/badge/go_vet-clean-00ADD8)
![scale](https://img.shields.io/badge/events-280k-orange)
![license](https://img.shields.io/badge/license-MIT-green)

A Model Context Protocol (MCP) server, in Go, that gives an LLM five diagnostic
tools over a 280,000-event synthetic Kubernetes cluster, plus a benchmark that
scores four anomaly-detection methods against the cluster's injected ground-truth
faults. It speaks JSON-RPC over stdio (`initialize`, `tools/list`, `tools/call`)
and drops straight into Claude Desktop.

## The challenge

Cluster alerting usually keys on pod restarts, and that is exactly wrong twice
over. Image-pull failures barely restart, so a restart alarm never sees them; and
flaky-but-healthy pods restart often, so a restart alarm fires on pods that are
fine. The result is an alerting method that is simultaneously blind and trigger
happy. This server's benchmark quantifies that, and shows what to alarm on instead.

## Use case

Use it as a worked example of an MCP tool server with a real evaluation behind its
tools: how to structure JSON-RPC tools, and why the detection logic behind
`detect_anomalies` should correlate hard-failure events rather than count restarts.

## MCP tools

| Tool | Description |
|---|---|
| `query_events` | Filter cluster events by namespace and/or type |
| `pod_health` | Summarise a pod's event counts |
| `detect_anomalies` | Flag anomalous pods by a chosen method |
| `root_cause` | Infer a pod's likely fault from its dominant event |
| `cluster_summary` | Top namespaces by problem-event rate |

## Headline result

280,000 events · 4,800 pods · 80 namespaces · 727 faulty pods · 12% flaky-healthy.

| Detection method | Precision | Recall | F1 | Pods flagged |
|---|---|---|---|---|
| restart_threshold | 0.314 | 0.294 | 0.304 | 682 |
| error_rate | 0.689 | 0.919 | 0.787 | 970 |
| zscore | 0.753 | 0.772 | 0.762 | 745 |
| correlation | **1.000** | **0.982** | **0.991** | 714 |

Root-cause inference accuracy (dominant-event mapping): **1.000** on faulty pods.

- **Restart-based alerting is the worst method by far (F1 0.30).** It misses
  image-pull faults, which barely restart, and flags flaky-healthy pods, which
  restart a lot. Both failure modes at once.
- **A global problem-rate threshold (error_rate) recovers recall (0.92)** but pays
  for it in precision (0.69) because flaky-healthy pods clear the bar.
- **Correlating hard-failure events (OOM, crash, image-pull, node) is near
  perfect (F1 0.99)** because those events are something a flaky-but-healthy pod
  never emits, so precision stays at 1.00 while recall stays high.
- The lesson for the tool: alarm on the *kind* of event, not the *rate* of
  restarts.

## Run it as an MCP server

```bash
go build -o bin/k8sdiag ./cmd/k8sdiag
./bin/k8sdiag serve     # JSON-RPC over stdio
```

Hook it into Claude Desktop (`claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "kubernetes-diagnostics": {
      "command": "/abs/path/to/bin/k8sdiag",
      "args": ["serve"]
    }
  }
}
```

A quick manual smoke test:

```bash
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | ./bin/k8sdiag serve
```

## Chart gallery

| | | |
|---|---|---|
| ![](results/figures/chart_1.png) | ![](results/figures/chart_2.png) | ![](results/figures/chart_3.png) |
| ![](results/figures/chart_4.png) | ![](results/figures/chart_5.png) | ![](results/figures/chart_6.png) |

## Test pyramid

```
            /\        detection + root-cause benchmark (bench_test)
           /  \
          /----\      MCP protocol: init/list/call/errors/serve (protocol_test)
         /      \
        /--------\    cluster generation + fault signatures (cluster_test)
       /__________\   12 tests total
```

## Quickstart

```bash
make test          # 12 tests
make bench         # 280k-event run, writes runs/latest/summary.json + 6 charts
go run ./cmd/k8sdiag info
```

## What is in the repo

```
cmd/k8sdiag/       CLI: info, bench, serve (MCP stdio)
internal/cluster/  deterministic 280k-event store with injected faults + flaky pods
internal/mcp/      JSON-RPC MCP server: initialize, tools/list, tools/call
internal/tools/    five diagnostic tools + four detection methods
internal/bench/    scores detection methods + root-cause against ground truth
internal/viz/      six go-chart PNGs (palette "Pager Red")
```

## References

1. Anthropic (2024). *Model Context Protocol Specification.*
2. Burns, B. et al. (2016). *Borg, Omega, and Kubernetes.* ACM Queue.
3. Chandola, V. et al. (2009). *Anomaly Detection: A Survey.* ACM Computing Surveys.
4. Beyer, B. et al. (2016). *Site Reliability Engineering.* O'Reilly.

## License

MIT.
