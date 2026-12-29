package bench

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/rest"
)

// emptyAPI answers every list with no items and remembers what was asked for.
type emptyAPI struct {
	mu       sync.Mutex
	requests []string
}

func (a *emptyAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if q := r.URL.Query(); q.Get("watch") != "" {
		if q.Get("sendInitialEvents") != "" {
			http.Error(w, "list first", http.StatusBadRequest) // client-go falls back to a list
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
		return
	}
	a.mu.Lock()
	a.requests = append(a.requests, r.URL.RequestURI()+" "+r.Header.Get("Accept"))
	a.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
}

// take returns the requests since the last call, in a stable order.
func (a *emptyAPI) take() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.requests
	a.requests = nil
	slices.Sort(out)
	return out
}

// A variant that sends exactly what the baseline sends measures nothing, and
// its row in the report reads as a finding.
func TestEveryVariantAsksForSomethingElseThanTheBaseline(t *testing.T) {
	requests := func(id VariantID) []string {
		api := &emptyAPI{}
		srv := httptest.NewServer(api)
		defer srv.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		v, err := Lookup(id)
		require.NoError(t, err)
		cs, opts, cleanup, err := v.Build(ctx, &rest.Config{Host: srv.URL, QPS: -1})
		require.NoError(t, err)
		defer cleanup()
		api.take() // building the variant is not part of a scenario
		for _, id := range AllScenarios() {
			require.NoError(t, ScenarioRegistry()[id].Run(ctx, cs, opts))
		}
		return api.take()
	}
	baseline := requests(V0Baseline)
	require.NotEmpty(t, baseline)
	for _, id := range AllVariants() {
		//exhaustive:ignore
		switch id {
		case V0Baseline, V8Fanout4, V9Fanout8, V10Fanout16, V12ConnPool:
			continue // the baseline, and the ones that change how many go at once
		case V1Protobuf:
			continue // client-go now asks for protobuf by itself, the baseline too
		}
		t.Run(string(id), func(t *testing.T) {
			assert.NotEqual(t, baseline, requests(id))
		})
	}
}
