package sections

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/YunusAndreasson/safina/internal/tui/theme"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func TestHarbourFitsAndKeepsTheClusterList(t *testing.T) {
	list := "Pick a cluster\nNAME\nproduction\nstaging"
	for _, size := range [][2]int{{1, 1}, {18, 8}, {34, 12}, {50, 12}, {80, 22}, {120, 34}, {160, 46}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			frame := Harbour(theme.Default(), size[0], size[1], list)
			require.Equal(t, size[1], lipgloss.Height(frame))
			for _, row := range strings.Split(frame, "\n") {
				require.Equal(t, size[0], ansi.StringWidth(row))
			}
			plain := ansi.Strip(frame)
			if size[1] >= 6 && size[0] >= 10 {
				require.Contains(t, plain, "staging", "the list always fits; the brand gives way")
			}
			if size[1] >= 12 && size[0] >= 22 {
				require.Contains(t, plain, "s a f i n a")
			}
			if size[1] >= 22 && size[0] >= 48 {
				require.Contains(t, plain, "#", "the sail shows when there is room, without colour")
				require.Contains(t, strings.Join(strings.Fields(plain), " "), "The Kubernetes TUI for teams that ship fast.")
			}
		})
	}
	require.Empty(t, Harbour(theme.Default(), 0, 10, list))
}

func TestWelcomeSailUsesPortableASCII(t *testing.T) {
	for _, art := range []string{sail16, sail28, sail40} {
		for _, r := range art {
			require.True(t, r == '\n' || (r >= ' ' && r <= '~'), "logo must render without Unicode block or braille glyphs")
		}
	}
}

// The app and the site say the same line. Only the owner changes it, and then
// in all of these at once (AGENTS.md); the card itself, site/public/og.jpg, is
// rendered from og.html by site/scripts/og.sh.
func TestTaglineIsTheSameInTheAppAndOnTheSite(t *testing.T) {
	const line, promise = "the kubernetes tui for teams that ship fast", "for teams that ship fast"
	breaks := regexp.MustCompile(`<br[^>]*>|&nbsp;`)
	for _, place := range []struct {
		file, text string
		times      int
	}{
		{"internal/tui/sections/welcome.go", line, 1},
		{"site/src/components/Opening.astro", line, 1},
		{"site/src/pages/index.astro", promise, 2}, // The title and the description.
		{"site/src/layouts/Base.astro", line, 1},
		{"site/scripts/og.html", line, 1},
	} {
		source, err := os.ReadFile(filepath.Join("..", "..", "..", place.file))
		require.NoError(t, err)
		text := strings.Join(strings.Fields(breaks.ReplaceAllString(string(source), " ")), " ")
		require.GreaterOrEqual(t, strings.Count(strings.ToLower(text), place.text), place.times, "%s lost the tagline", place.file)
	}
}
