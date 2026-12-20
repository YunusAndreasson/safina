package sections

import "github.com/YunusAndreasson/safina/internal/k8s"

// Namespace levels consistently show resource types; filters narrow that list.
func (t *Tree) appFolderRows() bool {
	switch t.Focus().Kind {
	case k8s.KindAllNamespacesFold, k8s.KindNamespaceFolder, k8s.KindNamespace:
		return true
	default:
		return false
	}
}

func appRowRef(a *k8s.AppInfo) NodeRef {
	return NodeRef{Kind: k8s.KindApp, SubKind: a.Kind, Namespace: a.Namespace, Name: a.Name, UID: a.UID, Display: a.Name, Health: a.Health}
}

func podRowRef(p *k8s.PodInfo) NodeRef {
	return NodeRef{Kind: k8s.KindPod, UID: p.UID, Namespace: p.Namespace, Name: p.Name, Display: p.Name, Health: k8s.PodHealth(*p)}
}

// ShowOverviewPreview supplies a transient cluster-root view. It is never
// inserted into the navigation cache or ingested as fresh metric samples;
// leaving and revisiting the root therefore still requires revalidation.
func (t *Tree) ShowOverviewPreview(ch *Children) {
	t.rowSnapshot = nil
	if t.Focus().Kind != k8s.KindContext || ch == nil || ch.Kind != k8s.KindNamespaceFolder {
		return
	}
	t.children = ch
	t.nsHealthCache = make(map[string]nsHealthSummary)
	for _, a := range ch.Apps {
		summary, ok := t.nsHealthCache[a.Namespace]
		if !ok {
			summary.worst = k8s.HealthHealthy
		}
		summary.worst = summary.worst.Worse(a.Health)
		summary.total++
		t.nsHealthCache[a.Namespace] = summary
		t.namespaceRecency.touch(a.Namespace)
	}
	t.pruneHealthRetention()
	t.Loading = false
	t.LoadErr = nil
	t.cursor = clamp(t.cursor, max(0, t.visibleCount()-1))
}

// Refreshes only need one identity. Avoid materializing a NodeRef for
// every pod or workload just to restore the cursor.
func (t *Tree) indexOfRow(prev NodeRef) int {
	if t.children == nil {
		return -1
	}
	switch {
	case t.children.Kind == k8s.KindPod:
		if prev.Kind != k8s.KindPod || prev.SubKind != "" {
			return -1
		}
		pods := t.filteredPods()
		for i := range pods {
			if pods[i].Name == prev.Name && pods[i].Namespace == prev.Namespace {
				return i
			}
		}
	case t.children.Kind == k8s.KindApp && !t.appFolderRows():
		if prev.Kind != k8s.KindApp {
			return -1
		}
		apps := t.filteredApps()
		for i := range apps {
			if apps[i].Name == prev.Name && apps[i].Namespace == prev.Namespace && apps[i].Kind == prev.SubKind {
				return i
			}
		}
	default:
		for i, r := range t.visibleRows() {
			if r.Kind == prev.Kind && r.SubKind == prev.SubKind && r.Name == prev.Name && r.Namespace == prev.Namespace {
				return i
			}
		}
	}
	return -1
}
