package bench

import (
	"testing"

	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/cluster"
	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/tools"
)

func TestRunProducesAllMethods(t *testing.T) {
	s := Run(cluster.DefaultSpec())
	if len(s.Results) != len(tools.Methods) {
		t.Fatalf("expected %d methods, got %d", len(tools.Methods), len(s.Results))
	}
	for _, r := range s.Results {
		if r.Precision < 0 || r.Precision > 1 || r.Recall < 0 || r.Recall > 1 {
			t.Fatalf("metric out of range: %+v", r)
		}
	}
}

func TestCorrelationBeatsRestartThresholdF1(t *testing.T) {
	s := Run(cluster.DefaultSpec())
	by := map[string]MethodResult{}
	for _, r := range s.Results {
		by[r.Method] = r
	}
	// the multi-signal correlation method should beat the single restart threshold,
	// which is blind to image-pull faults (low restarts)
	if by[string(tools.Correlation)].F1 <= by[string(tools.RestartThreshold)].F1 {
		t.Fatalf("correlation F1 %.3f should beat restart-threshold F1 %.3f",
			by[string(tools.Correlation)].F1, by[string(tools.RestartThreshold)].F1)
	}
}

func TestRootCauseAccuracyIsReasonable(t *testing.T) {
	s := Run(cluster.DefaultSpec())
	if s.RootCauseAccuracy < 0.8 {
		t.Fatalf("root-cause accuracy unexpectedly low: %.3f", s.RootCauseAccuracy)
	}
}
