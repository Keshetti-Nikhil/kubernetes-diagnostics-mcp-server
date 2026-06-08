package main

import (
	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/bench"
	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/viz"
)

func renderCharts(summary bench.Summary) error {
	return viz.RenderAll(summary, "results/figures")
}
