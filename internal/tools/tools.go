// Package tools implements the diagnostic logic and registers it as MCP tools.
package tools

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/cluster"
	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/mcp"
)

// Features aggregates a pod's event counts.
type Features struct {
	Namespace string
	Pod       string
	Total     int
	Restarts  int
	OOM       int
	Img       int
	Crash     int
	Node      int
}

// Problem returns the count of non-Normal events.
func (f Features) Problem() int { return f.Restarts + f.OOM + f.Img + f.Crash + f.Node }

// Key is the "namespace/pod" identifier.
func (f Features) Key() string { return f.Namespace + "/" + f.Pod }

// Diag holds the store and precomputed per-pod features.
type Diag struct {
	Store    *cluster.Store
	Features map[string]*Features
	order    []string
}

// New builds a Diag from a store.
func New(store *cluster.Store) *Diag {
	d := &Diag{Store: store, Features: map[string]*Features{}}
	for _, p := range store.Pods {
		key := p.Namespace + "/" + p.Name
		d.Features[key] = &Features{Namespace: p.Namespace, Pod: p.Name}
		d.order = append(d.order, key)
	}
	for _, e := range store.Events {
		f := d.Features[e.Namespace+"/"+e.Pod]
		if f == nil {
			continue
		}
		f.Total++
		switch e.Type {
		case cluster.PodRestart:
			f.Restarts++
		case cluster.OOMKilled:
			f.OOM++
		case cluster.ImagePull:
			f.Img++
		case cluster.CrashLoop:
			f.Crash++
		case cluster.NodeNotReady:
			f.Node++
		}
	}
	return d
}

// Method names an anomaly-detection strategy.
type Method string

const (
	RestartThreshold Method = "restart_threshold"
	ErrorRate        Method = "error_rate"
	ZScore           Method = "zscore"
	Correlation      Method = "correlation"
)

// Methods lists the detection strategies in report order.
var Methods = []Method{RestartThreshold, ErrorRate, ZScore, Correlation}

// Detect returns the set of pod keys flagged anomalous by a method.
func (d *Diag) Detect(m Method) map[string]bool {
	flagged := map[string]bool{}
	switch m {
	case RestartThreshold:
		// restart-rate alarm: catches restart-heavy faults but is blind to image-pull
		// faults (which barely restart) and trips on flaky-healthy pods.
		for k, f := range d.Features {
			if f.Total > 0 && float64(f.Restarts)/float64(f.Total) > 0.10 {
				flagged[k] = true
			}
		}
	case ErrorRate:
		// any-problem-rate alarm: a single global threshold over all problem events.
		for k, f := range d.Features {
			if f.Total > 0 && float64(f.Problem())/float64(f.Total) > 0.18 {
				flagged[k] = true
			}
		}
	case ZScore:
		// per-namespace z-score on problem-event counts; noisy in small namespaces.
		byNs := map[string][]*Features{}
		for _, f := range d.Features {
			byNs[f.Namespace] = append(byNs[f.Namespace], f)
		}
		for _, fs := range byNs {
			mean, std := meanStd(fs)
			for _, f := range fs {
				if std > 0 && (float64(f.Problem())-mean)/std > 1.3 {
					flagged[f.Key()] = true
				}
			}
		}
	case Correlation:
		// multi-signal: alarm on hard-failure events (OOM/crash/image) which the
		// flaky-healthy restart noise does not produce, so it keeps precision high
		// while still catching the low-restart image-pull faults.
		for k, f := range d.Features {
			if f.Total == 0 {
				continue
			}
			severeRate := float64(f.OOM+f.Crash+f.Img+f.Node) / float64(f.Total)
			if severeRate > 0.08 {
				flagged[k] = true
			}
		}
	}
	return flagged
}

func meanStd(fs []*Features) (float64, float64) {
	n := float64(len(fs))
	if n == 0 {
		return 0, 0
	}
	var sum float64
	for _, f := range fs {
		sum += float64(f.Problem())
	}
	mean := sum / n
	var v float64
	for _, f := range fs {
		d := float64(f.Problem()) - mean
		v += d * d
	}
	return mean, math.Sqrt(v / n)
}

// RootCause maps a pod's dominant problem event to a likely fault label.
func (d *Diag) RootCause(key string) cluster.Fault {
	f := d.Features[key]
	if f == nil {
		return cluster.Healthy
	}
	counts := map[cluster.Fault]int{
		cluster.FaultOOM: f.OOM, cluster.FaultImg: f.Img,
		cluster.FaultCrsh: f.Crash, cluster.FaultNode: f.Node,
	}
	best, bestN := cluster.Healthy, 0
	for fault, n := range counts {
		if n > bestN {
			best, bestN = fault, n
		}
	}
	return best
}

// Register wires the diagnostic tools into an MCP server.
func (d *Diag) Register(s *mcp.Server) {
	s.Register("query_events", "Filter cluster events by namespace and/or type (max 50 returned).",
		map[string]any{"type": "object", "properties": map[string]any{
			"namespace": map[string]any{"type": "string"}, "type": map[string]any{"type": "string"},
		}},
		func(args json.RawMessage) (any, error) {
			var a struct{ Namespace, Type string }
			_ = json.Unmarshal(args, &a)
			out := []cluster.Event{}
			for _, e := range d.Store.Events {
				if a.Namespace != "" && e.Namespace != a.Namespace {
					continue
				}
				if a.Type != "" && string(e.Type) != a.Type {
					continue
				}
				out = append(out, e)
				if len(out) >= 50 {
					break
				}
			}
			return map[string]any{"events": out, "count": len(out)}, nil
		})

	s.Register("pod_health", "Summarise a pod's event counts.",
		map[string]any{"type": "object", "properties": map[string]any{
			"namespace": map[string]any{"type": "string"}, "pod": map[string]any{"type": "string"},
		}, "required": []string{"namespace", "pod"}},
		func(args json.RawMessage) (any, error) {
			var a struct{ Namespace, Pod string }
			_ = json.Unmarshal(args, &a)
			f := d.Features[a.Namespace+"/"+a.Pod]
			if f == nil {
				return nil, fmt.Errorf("pod not found: %s/%s", a.Namespace, a.Pod)
			}
			return f, nil
		})

	s.Register("detect_anomalies", "Flag anomalous pods using a detection method.",
		map[string]any{"type": "object", "properties": map[string]any{
			"method": map[string]any{"type": "string", "enum": []string{"restart_threshold", "error_rate", "zscore", "correlation"}},
		}, "required": []string{"method"}},
		func(args json.RawMessage) (any, error) {
			var a struct{ Method string }
			_ = json.Unmarshal(args, &a)
			flagged := d.Detect(Method(a.Method))
			keys := make([]string, 0, len(flagged))
			for k := range flagged {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return map[string]any{"flagged": keys, "count": len(keys)}, nil
		})

	s.Register("root_cause", "Infer the likely fault for a pod from its dominant event type.",
		map[string]any{"type": "object", "properties": map[string]any{
			"namespace": map[string]any{"type": "string"}, "pod": map[string]any{"type": "string"},
		}, "required": []string{"namespace", "pod"}},
		func(args json.RawMessage) (any, error) {
			var a struct{ Namespace, Pod string }
			_ = json.Unmarshal(args, &a)
			return map[string]any{"cause": string(d.RootCause(a.Namespace + "/" + a.Pod))}, nil
		})

	s.Register("cluster_summary", "Top namespaces by problem-event rate.",
		map[string]any{"type": "object", "properties": map[string]any{}},
		func(_ json.RawMessage) (any, error) {
			type nsStat struct {
				Namespace string  `json:"namespace"`
				Rate      float64 `json:"problem_rate"`
			}
			agg := map[string][2]int{} // problem, total
			for _, f := range d.Features {
				p := agg[f.Namespace]
				agg[f.Namespace] = [2]int{p[0] + f.Problem(), p[1] + f.Total}
			}
			stats := []nsStat{}
			for ns, pt := range agg {
				if pt[1] > 0 {
					stats = append(stats, nsStat{ns, float64(pt[0]) / float64(pt[1])})
				}
			}
			sort.Slice(stats, func(i, j int) bool { return stats[i].Rate > stats[j].Rate })
			if len(stats) > 10 {
				stats = stats[:10]
			}
			return map[string]any{"top_namespaces": stats}, nil
		})
}
