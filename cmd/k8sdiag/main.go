// Command k8sdiag runs the Kubernetes-diagnostics MCP server and its benchmark.
//
//	k8sdiag info
//	k8sdiag bench [-out DIR] [-events N] [-seed S]
//	k8sdiag serve            # MCP JSON-RPC server on stdio
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/bench"
	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/cluster"
	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/mcp"
	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/tools"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: k8sdiag <info|bench|serve>")
		os.Exit(1)
	}
	switch os.Args[1] {
	case "info":
		s := cluster.DefaultSpec()
		fmt.Printf("Events: %d  Namespaces: %d  Pods/ns: %d  Fault fraction: %.2f\n",
			s.NEvents, s.NNamespaces, s.PodsPerNs, s.FaultFrac)
	case "bench":
		runBench(os.Args[2:])
	case "serve":
		serve()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		os.Exit(1)
	}
}

func runBench(args []string) {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	out := fs.String("out", "runs/latest", "output directory")
	events := fs.Int("events", cluster.DefaultSpec().NEvents, "number of events")
	seed := fs.Int64("seed", cluster.DefaultSpec().Seed, "random seed")
	_ = fs.Parse(args)

	spec := cluster.DefaultSpec()
	spec.NEvents = *events
	spec.Seed = *seed
	summary := bench.Run(spec)

	_ = os.MkdirAll(*out, 0o755)
	b, _ := json.MarshalIndent(summary, "", "  ")
	_ = os.WriteFile(filepath.Join(*out, "summary.json"), b, 0o644)

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "events %d  pods %d  faulty %d  root-cause acc %.3f\n",
		summary.NEvents, summary.NPods, summary.NFaulty, summary.RootCauseAccuracy)
	fmt.Fprintln(w, "method\tprecision\trecall\tF1\tflagged")
	for _, r := range summary.Results {
		fmt.Fprintf(w, "%s\t%.3f\t%.3f\t%.3f\t%d\n", r.Method, r.Precision, r.Recall, r.F1, r.NFlagged)
	}
	w.Flush()

	// import viz lazily to keep serve path dependency-light at runtime
	if err := renderCharts(summary); err != nil {
		fmt.Fprintln(os.Stderr, "chart error:", err)
		os.Exit(1)
	}
	fmt.Println("wrote summary.json + 6 charts")
}

func serve() {
	spec := cluster.DefaultSpec()
	store := cluster.Generate(spec)
	srv := mcp.NewServer("kubernetes-diagnostics", "0.5.0")
	tools.New(store).Register(srv)
	if err := srv.Serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "serve error:", err)
		os.Exit(1)
	}
}
