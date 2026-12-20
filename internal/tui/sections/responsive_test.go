package sections

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/YunusAndreasson/safina/internal/config"
	"github.com/YunusAndreasson/safina/internal/k8s"
)

func TestResourceTableBudgets(t *testing.T) {
	n := strings.Repeat("payments-", 6) + "x9b2p"
	for _, children := range []*Children{
		{Kind: k8s.KindContextList, Contexts: []config.ContextInfo{{Name: "開発-👩‍💻-" + n, Cluster: "cluster-" + n, User: "user-" + n}}},
		{Kind: k8s.KindApp, Apps: []k8s.AppInfo{{Name: n, Namespace: n, Ready: "1000/1000", Kind: k8s.AppKindDeployment, CPU: 20, HPA: &k8s.HPABadge{Current: 1000}}, {Name: "other", Namespace: "default", Kind: k8s.AppKindDeployment}}},
		{Kind: k8s.KindPod, Pods: []k8s.PodInfo{{Name: n, Namespace: n, Status: "CrashLoopBackOff", CPU: 20, Restarts: 12345, NodeName: n, IP: "2001:db8:aaaa:bbbb:cccc:dddd:eeee:ffff"}, {Name: "other", Namespace: "default", Status: "Running"}}},
		{Kind: k8s.KindContainer, Containers: []k8s.ContainerInfo{{Name: n, Image: n, Kind: "init", CPU: 20, Restarts: 12345}}},
		{Kind: k8s.KindNodePool, Pools: []k8s.NodePoolInfo{{Name: n}}},
		{Kind: k8s.KindNode, Nodes: []k8s.NodeInfo{{Name: n}}},
		{Kind: k8s.KindNamespace, Namespaces: []k8s.NamespaceInfo{{Name: n}}},
		{Kind: k8s.KindConfigMap, ConfigMaps: []k8s.ConfigMapInfo{{Name: n}}},
		{Kind: k8s.KindService, Services: []k8s.ServiceInfo{{Name: n, Type: "LoadBalancer", Ports: n}}},
		{Kind: k8s.KindIngress, Ingresses: []k8s.IngressInfo{{Name: n, Class: n, Hosts: n}}},
		{Kind: k8s.KindSecret, Secrets: []k8s.SecretInfo{{Name: n, Type: "example.com/custom-long-type"}}},
		{Kind: k8s.KindPVC, PVCs: []k8s.PVCInfo{{Name: n, VolumeName: n, StorageClass: n}}},
		{Kind: k8s.KindPV, PVs: []k8s.PVInfo{{Name: n, Claim: n}}},
		{Kind: k8s.KindGenericResource, Generic: []k8s.GenericResource{{Name: n, Namespace: n, Status: n}}},
	} {
		t.Run(children.Kind, func(t *testing.T) {
			f := newKindRowFixture(t)
			f.tr.children = children
			wantRows := 2
			if children.Kind == k8s.KindContextList || children.Kind == k8s.KindPod || children.Kind == k8s.KindApp {
				wantRows = 3
			}
			for w := 48; w <= 318; w++ {
				body := f.tr.renderBody(f.ctx, w, 10)
				if lipgloss.Width(body) > w || lipgloss.Height(body) != wantRows || !strings.Contains(ansi.Strip(body), "x9b2p") {
					t.Fatalf("budget %d, got %dx%d\n%s", w, lipgloss.Width(body), lipgloss.Height(body), ansi.Strip(body))
				}
			}
		})
	}
}

func TestInspectorFitsWideLabels(t *testing.T) {
	for w := 1; w <= 25; w++ {
		assert.LessOrEqual(t, ansi.StringWidth(truncate("東京開発環境-👩‍💻-é-xyz99", w)), w)
	}
}
