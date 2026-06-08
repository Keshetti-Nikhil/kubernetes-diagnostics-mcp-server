// Package bench scores the anomaly-detection methods and root-cause inference
// against the cluster's injected ground-truth faults.
package bench

import (
	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/cluster"
	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/tools"
)

// MethodResult is one detection method's scorecard.
type MethodResult struct {
	Method    string  `json:"method"`
	Precision float64 `json:"precision"`
	Recall    float64 `json:"recall"`
	F1        float64 `json:"f1"`
	NFlagged  int     `json:"n_flagged"`
}

// Summary is the full benchmark output.
type Summary struct {
	Spec              cluster.Spec   `json:"spec"`
	NEvents           int            `json:"n_events"`
	NPods             int            `json:"n_pods"`
	NFaulty           int            `json:"n_faulty"`
	Results           []MethodResult `json:"results"`
	RootCauseAccuracy float64        `json:"root_cause_accuracy"`
}

// Run generates a cluster and scores every detection method plus root-cause.
func Run(spec cluster.Spec) Summary {
	store := cluster.Generate(spec)
	d := tools.New(store)

	faulty := map[string]bool{}
	for _, p := range store.Pods {
		if p.Fault != cluster.Healthy {
			faulty[p.Namespace+"/"+p.Name] = true
		}
	}

	results := make([]MethodResult, 0, len(tools.Methods))
	for _, m := range tools.Methods {
		flagged := d.Detect(m)
		tp, fp := 0, 0
		for k := range flagged {
			if faulty[k] {
				tp++
			} else {
				fp++
			}
		}
		fn := len(faulty) - tp
		results = append(results, MethodResult{Method: string(m), NFlagged: len(flagged)}.scored(tp, fp, fn))
	}

	// root-cause accuracy over the faulty pods
	correct := 0
	for _, p := range store.Pods {
		if p.Fault == cluster.Healthy {
			continue
		}
		if d.RootCause(p.Namespace+"/"+p.Name) == p.Fault {
			correct++
		}
	}
	rca := 0.0
	if len(faulty) > 0 {
		rca = float64(correct) / float64(len(faulty))
	}

	return Summary{
		Spec: spec, NEvents: len(store.Events), NPods: len(store.Pods), NFaulty: len(faulty),
		Results: results, RootCauseAccuracy: rca,
	}
}

func (r MethodResult) scored(tp, fp, fn int) MethodResult {
	if tp+fp > 0 {
		r.Precision = float64(tp) / float64(tp+fp)
	}
	if tp+fn > 0 {
		r.Recall = float64(tp) / float64(tp+fn)
	}
	if r.Precision+r.Recall > 0 {
		r.F1 = 2 * r.Precision * r.Recall / (r.Precision + r.Recall)
	}
	return r
}
