package k8s

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// The header's health figures are what an operator sees first. A cordoned
// node isn't ready for work, a crash-looping pod still has phase Running, and
// a failed node list must be an error so the last figures stay on screen
// instead of dropping to zero.
func TestLoadClusterHealthCountsWhatNeedsAttention(t *testing.T) {
	node := func(name, spec, ready string) string {
		return fmt.Sprintf(`{"metadata":{"name":%q},"spec":%s,"status":{"allocatable":{"cpu":"2","memory":"4Gi"},"conditions":[{"type":"Ready","status":%q}]}}`, name, spec, ready)
	}
	pod := func(name, phase, containers string) string {
		return fmt.Sprintf(`{"metadata":{"namespace":"shop","name":%q},"status":{"phase":%q,"containerStatuses":[%s]}}`, name, phase, containers)
	}
	const crashing = `{"name":"c","state":{"waiting":{"reason":"CrashLoopBackOff"}}}`
	nodesFail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/nodes":
			if nodesFail {
				w.WriteHeader(http.StatusForbidden)
				_, _ = fmt.Fprint(w, `{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"Forbidden","code":403}`)
				return
			}
			_, _ = fmt.Fprintf(w, `{"kind":"NodeList","apiVersion":"v1","items":[%s,%s,%s]}`,
				node("up", `{}`, "True"), node("cordoned", `{"unschedulable":true}`, "True"), node("down", `{}`, "False"))
		case "/api/v1/pods":
			_, _ = fmt.Fprintf(w, `{"kind":"PodList","apiVersion":"v1","items":[%s,%s,%s,%s]}`,
				pod("ok", "Running", ""), pod("looping", "Running", crashing+","+crashing), pod("waiting", "Pending", ""), pod("done", "Succeeded", ""))
		case "/apis/metrics.k8s.io/v1beta1/nodes":
			_, _ = fmt.Fprint(w, `{"items":[{"metadata":{"name":"up"},"timestamp":"2026-12-28T10:00:00Z","window":"15s","usage":{"cpu":"500m","memory":"1Gi"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cs, err := kubernetes.NewForConfig(&rest.Config{Host: server.URL})
	require.NoError(t, err)

	health, err := LoadClusterHealth(t.Context(), cs)
	require.NoError(t, err)
	require.Equal(t, ClusterHealth{
		NodesTotal: 3, NodesReady: 1,
		PodsTotal: 4, PodsRunning: 2, PodsPending: 1, PodsCrashing: 1,
		CPUUsed: 500, CPUAlloc: 6000, MemUsed: 1 << 30, MemAlloc: 12 << 30,
	}, health)

	nodesFail = true
	_, err = LoadClusterHealth(t.Context(), cs)
	require.Error(t, err)
}
