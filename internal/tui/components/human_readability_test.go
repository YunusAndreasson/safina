package components

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/YunusAndreasson/safina/internal/tui/theme"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func TestReplicaNamesKeepDistinctSuffixes(t *testing.T) {
	first := TruncMiddlePad("ledger-api-b86f95fc8-cb929", 12)
	second := TruncMiddlePad("ledger-api-b86f95fc8-pqfln", 12)
	require.NotEqual(t, first, second)
	require.Contains(t, first, "cb929")
	require.Contains(t, second, "pqfln")
	require.Equal(t, 12, ansi.StringWidth(first))
}

func TestStatusRowStaysOnOneLineWithLongFilter(t *testing.T) {
	th := theme.Default()
	f := NewFilter(th)
	f.input.SetValue(strings.Repeat("filter", 20))
	f.Close()
	row := RenderModalStatusBar(th, 50, f, []Indicator{{Text: "123/500 matches"}, {Text: "scroll paused"}, {Text: "UTC"}})
	require.LessOrEqual(t, lipgloss.Width(row), 48)
	require.Equal(t, 1, lipgloss.Height(row))
}

func TestNamesFitTerminalCells(t *testing.T) {
	th := theme.Default()
	for _, name := range []string{"東京開発環境東京開発環境", "e\u0301-👩‍💻-北欧-🇸🇪-xyz99", "\x1b[31m界界界界界界界界\x1b[m"} {
		for w := 1; w <= 32; w++ {
			require.Equal(t, w, ansi.StringWidth(TruncMiddlePad(name, w)))
			require.Equal(t, w, ansi.StringWidth(FitLine(name, w)))
			require.LessOrEqual(t, ansi.StringWidth(th.StatusGlyph(name, w, lipgloss.NewStyle())), w)
		}
	}
}

func TestLongClusterAndReplicaRemainDistinct(t *testing.T) {
	th := theme.Default()
	cluster := strings.Repeat("東京-", 30) + "prod"
	in := TopbarInput{Crumbs: []Crumb{{Label: cluster, Pinned: true}, {Label: strings.Repeat("api-", 40) + "cb929"}}}
	for w := 50; w <= 240; w++ {
		bar := Topbar(th, w, in)
		require.Equal(t, 1, lipgloss.Height(bar))
		require.Equal(t, w, lipgloss.Width(bar))
		require.Contains(t, ansi.Strip(bar), "prod")
		require.Contains(t, ansi.Strip(bar), "cb929")
	}
}
