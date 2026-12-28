package tui

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/YunusAndreasson/safina/internal/config"
	"github.com/YunusAndreasson/safina/internal/k8s"
	"github.com/YunusAndreasson/safina/internal/tui/sections"
)

// Exercise the full header threshold on each axis, then shrink after the
// largest window to catch stale measurements.
var responsiveSizes = [][2]int{
	{50, 14},
	{80, 24},
	{99, 35},
	{100, 34},
	{100, 35},
	{128, 36},
	{144, 42},
	{172, 48},
	{240, 64},
	{320, 90},
	{60, 16},
}

func TestResponsiveResourceFrames(t *testing.T) {
	m := pageModel(t)
	name := strings.Repeat("payments-", 24) + "x9b2p"
	ns := strings.Repeat("testing-", 7) + "east"
	m.ctx.ActiveContext = strings.Repeat("開発-👩‍💻-é-", 12) + "prod"
	m.tree.SetChildren(m.tree.Path(), &sections.Children{Kind: k8s.KindApp, Apps: []k8s.AppInfo{{Kind: k8s.AppKindDeployment, Namespace: ns, Name: name, UID: "app"}}})
	m.pfTarget.Kind = "Pod"
	m.pfTarget.Name = name
	m.pfTarget.Namespace = ns
	m.pfInput.SetValue("8080:80")
	m.edit = &editSession{Kind: "ConfigMap", Namespace: ns, Name: name, Orig: []byte("a\n"), Edited: []byte("b\n")}
	for _, size := range responsiveSizes {
		w, h := size[0], size[1]
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		check := func(label, frame string) {
			t.Helper()
			require.True(t, utf8.ValidString(frame), label)
			require.NotContains(t, frame, "�", label)
			require.LessOrEqual(t, lipgloss.Width(frame), w, "%s at %dx%d", label, w, h)
			require.LessOrEqual(t, lipgloss.Height(frame), h, "%s at %dx%d\n%s", label, w, h, ansi.Strip(frame))
		}
		check("list", m.View().Content)
		forward := m.renderPortForwardModal()
		check("forward", forward)
		require.Contains(t, strings.Split(ansi.Strip(forward), "\n")[m.modalInputRow+2], "8080:80")
		require.Contains(t, ansi.Strip(forward), "↵ start")
		check("scale", m.renderScaleModal())
		confirmation := m.renderConfirmModal("delete deployment", name)
		check("delete", confirmation)
		require.Contains(t, ansi.Strip(confirmation), "esc cancel")
		require.Contains(t, ansi.Strip(confirmation), "x9b2p")
		edit := m.renderEditConfirmModal()
		check("edit", edit)
		require.Contains(t, ansi.Strip(edit), "Apply edits")
		require.Contains(t, ansi.Strip(edit), "esc cancel")
		m.handleKey(keyMsg("enter"))
		loadPods(m)
		check("pods", m.View().Content)
		m.handleKey(keyMsg("tab"))
		check("details", m.View().Content)
		m.handleKey(keyMsg("esc"))
	}
}

// TestMinikubeResponsivePods only reads the named local profile. No workloads
// need to be installed because Minikube supplies kube-system pods.
func TestMinikubeResponsivePods(t *testing.T) {
	if os.Getenv("SAFINA_E2E") == "" {
		t.Skip("set SAFINA_E2E=1 to run")
	}
	cfg, err := config.LoadKubeConfig("")
	require.NoError(t, err)
	require.Contains(t, cfg.Contexts, "minikube")
	client, err := k8s.NewClient(cfg, "minikube")
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pods, err := client.ListPodsAcrossNamespaces(ctx, []string{"kube-system"})
	require.NoError(t, err)
	require.NotEmpty(t, pods)
	m := NewModel(&k8s.Manager{}, &config.AppConfig{})
	t.Cleanup(m.ctx.Cancel)
	m.ctx.ActiveContext = "minikube"
	m.tree.PushContext("minikube")
	m.tree.SetChildren(m.tree.Path(), &sections.Children{Kind: k8s.KindPod, Pods: pods})
	for _, size := range responsiveSizes {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		frame := m.View().Content
		require.LessOrEqual(t, lipgloss.Width(frame), size[0])
		require.LessOrEqual(t, lipgloss.Height(frame), size[1])
		require.Contains(t, ansi.Strip(frame), "minikube")
		require.Contains(t, ansi.Strip(frame), "NAME")
		m.handleKey(keyMsg("down"))
	}
}

func TestResponsiveOverlaysAndTools(t *testing.T) {
	m := pageModel(t)
	m.handleKey(keyMsg("enter"))
	loadPods(m)
	m.clusters.Open([]config.ContextInfo{{Name: strings.Repeat("東京-", 40) + "prod"}}, "demo")
	m.browser.Open(nil, nil)
	m.palette.Open([]sections.PaletteEntry{})
	for _, size := range responsiveSizes {
		w, h := size[0], size[1]
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		for _, current := range []state{
			stateMain, stateLogView, stateEventsView, stateDescribeView,
			stateHotView, stateForwardsList, stateChatView, stateHelp, stateBrowser,
			stateClusters, statePalette, stateScaleInput, statePortForwardInput,
			stateDeleteConfirm, stateRestartPodConfirm, stateRollbackConfirm,
			stateRestartConfirm, stateCordonConfirm, stateDrainConfirm,
		} {
			m.state = current
			view := m.View()
			require.NotEmpty(t, view.Content)
			require.True(t, utf8.ValidString(view.Content))
			require.LessOrEqual(t, lipgloss.Width(view.Content), w, "state %v at %dx%d", current, w, h)
			require.LessOrEqual(t, lipgloss.Height(view.Content), h, "state %v at %dx%d", current, w, h)
			if view.Cursor != nil {
				require.True(t, view.Cursor.X >= 0 && view.Cursor.X < w && view.Cursor.Y >= 0 && view.Cursor.Y < h, "cursor %v in state %v at %dx%d", view.Cursor, current, w, h)
			}
		}
	}
}

func TestResizePromptFitsSmallWindow(t *testing.T) {
	m := pageModel(t)
	m.state = statePortForwardInput
	for _, size := range [][2]int{{49, 13}, {26, 6}, {8, 2}, {1, 1}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := m.View()
		require.Nil(t, view.Cursor)
		require.LessOrEqual(t, lipgloss.Width(view.Content), size[0])
		require.LessOrEqual(t, lipgloss.Height(view.Content), size[1])
	}
}
