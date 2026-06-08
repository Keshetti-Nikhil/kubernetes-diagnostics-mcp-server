// Package cluster is a deterministic synthetic Kubernetes event store.
//
// Pods are either healthy or carry one injected fault (OOM, image-pull,
// crashloop, or node pressure). Each fault has a distinct event signature, which
// is the ground truth the diagnostic tools and the anomaly-detection benchmark
// are scored against.
package cluster

import (
	"math/rand"
	"sort"
)

// EventType is a Kubernetes-style pod event.
type EventType string

const (
	Normal       EventType = "Normal"
	PodRestart   EventType = "PodRestart"
	OOMKilled    EventType = "OOMKilled"
	ImagePull    EventType = "ImagePullError"
	CrashLoop    EventType = "CrashLoopBackOff"
	NodeNotReady EventType = "NodeNotReady"
)

// Fault labels a pod's injected failure mode (or healthy).
type Fault string

const (
	Healthy   Fault = "healthy"
	FaultOOM  Fault = "oom"
	FaultImg  Fault = "image"
	FaultCrsh Fault = "crashloop"
	FaultNode Fault = "node"
)

// Faults lists the non-healthy fault types.
var Faults = []Fault{FaultOOM, FaultImg, FaultCrsh, FaultNode}

// Event is a single timestamped pod event.
type Event struct {
	Namespace string    `json:"namespace"`
	Pod       string    `json:"pod"`
	Type      EventType `json:"type"`
	Minute    int       `json:"minute"`
}

// Pod holds a pod's identity and its (hidden) ground-truth fault. Noisy marks a
// healthy-but-flaky pod that emits extra restarts; it is not a fault, so flagging
// it costs precision.
type Pod struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Fault     Fault  `json:"-"`
	Noisy     bool   `json:"-"`
}

// Store is the generated cluster: events plus the pod roster.
type Store struct {
	Events []Event
	Pods   []Pod
}

// Spec parameterises generation.
type Spec struct {
	NEvents     int
	NNamespaces int
	PodsPerNs   int
	FaultFrac   float64 // fraction of pods that carry a fault
	NoisyFrac   float64 // fraction of (healthy) pods that are flaky
	WindowMin   int     // time window in minutes
	Seed        int64
}

// DefaultSpec returns the standard benchmark spec (~280k events). Many pods and a
// modest event budget mean ~58 events per pod, so per-pod estimates are noisy and
// the fault signatures overlap the flaky-healthy ones, as in a real cluster.
func DefaultSpec() Spec {
	return Spec{NEvents: 280_000, NNamespaces: 80, PodsPerNs: 60, FaultFrac: 0.15, NoisyFrac: 0.12, WindowMin: 1440, Seed: 0xC0FFEE}
}

// signature is the per-event-type weight a pod emits, given its fault and whether
// it is a flaky-healthy pod. Fault signatures are deliberately subtle and overlap
// the flaky-healthy restart rate, so no single threshold separates them cleanly.
func signature(f Fault, noisy bool) map[EventType]float64 {
	switch f {
	case FaultOOM:
		return map[EventType]float64{Normal: 0.74, PodRestart: 0.10, OOMKilled: 0.16}
	case FaultImg: // image-pull faults barely restart, so restart-based detection misses them
		return map[EventType]float64{Normal: 0.70, ImagePull: 0.27, PodRestart: 0.03}
	case FaultCrsh:
		return map[EventType]float64{Normal: 0.72, CrashLoop: 0.16, PodRestart: 0.12}
	case FaultNode:
		return map[EventType]float64{Normal: 0.78, NodeNotReady: 0.18, PodRestart: 0.04}
	default:
		if noisy { // healthy but flaky: restart rate rivals real faults -> false-positive bait
			return map[EventType]float64{Normal: 0.80, PodRestart: 0.20}
		}
		return map[EventType]float64{Normal: 0.985, PodRestart: 0.015}
	}
}

func sampleType(r *rand.Rand, sig map[EventType]float64) EventType {
	x := r.Float64()
	var cum float64
	// deterministic order for reproducibility
	order := []EventType{Normal, PodRestart, OOMKilled, ImagePull, CrashLoop, NodeNotReady}
	for _, t := range order {
		cum += sig[t]
		if x < cum {
			return t
		}
	}
	return Normal
}

// Generate builds a deterministic event store.
func Generate(s Spec) *Store {
	r := rand.New(rand.NewSource(s.Seed))
	pods := make([]Pod, 0, s.NNamespaces*s.PodsPerNs)
	for n := 0; n < s.NNamespaces; n++ {
		ns := nsName(n)
		for p := 0; p < s.PodsPerNs; p++ {
			f, noisy := Healthy, false
			if r.Float64() < s.FaultFrac {
				f = Faults[r.Intn(len(Faults))]
			} else if r.Float64() < s.NoisyFrac {
				noisy = true
			}
			pods = append(pods, Pod{Namespace: ns, Name: podName(n, p), Fault: f, Noisy: noisy})
		}
	}

	events := make([]Event, 0, s.NEvents)
	for i := 0; i < s.NEvents; i++ {
		pod := pods[r.Intn(len(pods))]
		t := sampleType(r, signature(pod.Fault, pod.Noisy))
		events = append(events, Event{Namespace: pod.Namespace, Pod: pod.Name, Type: t, Minute: r.Intn(s.WindowMin)})
	}
	sort.Slice(events, func(a, b int) bool { return events[a].Minute < events[b].Minute })
	return &Store{Events: events, Pods: pods}
}

func nsName(i int) string     { return "ns-" + itoa(i) }
func podName(n, p int) string { return "pod-" + itoa(n) + "-" + itoa(p) }

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
