package sections

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/YunusAndreasson/safina/internal/k8s"
)

// TestAvailableTabs_OrderAndPresence pins the resource page's tabs: what
// the resource holds first, then what it is (Details, always present), then
// how it behaves. Tool pages are not tabs.
func TestAvailableTabs_OrderAndPresence(t *testing.T) {
	cases := map[string]struct {
		avail WSTabAvailability
		want  []WorkspaceTab
	}{
		"a leaf has only Details": {
			avail: WSTabAvailability{},
			want:  []WorkspaceTab{WSTabDetails},
		},
		"an app holds pods": {
			avail: WSTabAvailability{Children: true, Logs: true, Events: true, Yaml: true, Metrics: true},
			want:  []WorkspaceTab{WSTabChildren, WSTabDetails, WSTabLogs, WSTabEvents, WSTabYaml, WSTabMetrics},
		},
		"a ConfigMap": {
			avail: WSTabAvailability{Events: true, Yaml: true},
			want:  []WorkspaceTab{WSTabDetails, WSTabEvents, WSTabYaml},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, AvailableTabs(tc.avail))
		})
	}
}

func TestALeafHasNoChildrenTab(t *testing.T) {
	assert.Empty(t, ChildrenLabel(k8s.KindConfigMap))
}
