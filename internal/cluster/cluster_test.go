package cluster

import "testing"

func TestGenerateDeterministic(t *testing.T) {
	a := Generate(Spec{NEvents: 5000, NNamespaces: 5, PodsPerNs: 10, FaultFrac: 0.2, WindowMin: 100, Seed: 7})
	b := Generate(Spec{NEvents: 5000, NNamespaces: 5, PodsPerNs: 10, FaultFrac: 0.2, WindowMin: 100, Seed: 7})
	if len(a.Events) != len(b.Events) {
		t.Fatal("event count differs")
	}
	for i := range a.Events {
		if a.Events[i] != b.Events[i] {
			t.Fatalf("event %d differs", i)
		}
	}
}

func TestEventCountMatchesSpec(t *testing.T) {
	s := Generate(Spec{NEvents: 12000, NNamespaces: 4, PodsPerNs: 8, FaultFrac: 0.2, WindowMin: 100, Seed: 1})
	if len(s.Events) != 12000 {
		t.Fatalf("expected 12000 events, got %d", len(s.Events))
	}
	if len(s.Pods) != 32 {
		t.Fatalf("expected 32 pods, got %d", len(s.Pods))
	}
}

func TestFaultyPodsEmitSignatureEvents(t *testing.T) {
	s := Generate(Spec{NEvents: 60000, NNamespaces: 6, PodsPerNs: 10, FaultFrac: 0.3, WindowMin: 200, Seed: 3})
	// count OOM events attributable to oom-faulted pods vs others
	oomPods := map[string]bool{}
	for _, p := range s.Pods {
		if p.Fault == FaultOOM {
			oomPods[p.Namespace+"/"+p.Name] = true
		}
	}
	var oomFromFaulty, oomTotal int
	for _, e := range s.Events {
		if e.Type == OOMKilled {
			oomTotal++
			if oomPods[e.Namespace+"/"+e.Pod] {
				oomFromFaulty++
			}
		}
	}
	if oomTotal == 0 || oomFromFaulty*100 < oomTotal*80 {
		t.Fatalf("OOM events should concentrate in oom-faulted pods: %d/%d", oomFromFaulty, oomTotal)
	}
}
