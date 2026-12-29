package sections

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/YunusAndreasson/safina/internal/k8s"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func TestHotMetricsStayVisibleInNarrowPanes(t *testing.T) {
	c := newEventsCtx()
	hot := NewHot()
	hot.items = []k8s.PodInfo{{Name: "payments-api-long-deployment-name-abc12", Namespace: "payments", CPU: 250, Memory: 64 * 1024 * 1024, Status: "Running"}}
	for _, width := range []int{28, 42, 60, 100, 150} {
		body := hot.Body(c, width, 12)
		require.LessOrEqual(t, lipgloss.Width(body), width)
		plain := ansi.Strip(body)
		require.Contains(t, plain, "250m")
		require.Contains(t, plain, "abc12")
		require.Contains(t, plain, "mem")
		lines := strings.Split(plain, "\n")
		prefix, _, found := strings.Cut(lines[1], "250m")
		require.True(t, found)
		require.Equal(t, strings.Index(lines[0], "cpu")+3, ansi.StringWidth(prefix)+4, "CPU values must align with their heading")
		require.LessOrEqual(t, len(strings.Split(body, "\n")), 12)
	}
}
