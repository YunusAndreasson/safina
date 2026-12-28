package components

import (
	"image/color"
	"strings"
	"time"

	"github.com/YunusAndreasson/safina/internal/metrics"

	"charm.land/lipgloss/v2"

	"github.com/YunusAndreasson/safina/internal/tui/theme"
)

// MetricBuffer is a cached compact view of a shared observation series.
// Samples are owned by metrics.Store, not copied into per-metric buffers.
type MetricBuffer struct {
	Series     *metrics.Series
	Memory     bool
	cached     string
	cacheKey   sparkKey
	cacheTheme *theme.Theme
	cacheBG    color.Color
}

type sparkKey struct {
	series                         *metrics.Series
	revision                       uint64
	width                          int
	bucket                         int64
	dim, full, memory, placeholder bool
}

func Sparkline(t *theme.Theme, b *MetricBuffer, width int, bg lipgloss.Style) string {
	return metricSpark(t, b, width, bg, false, false)
}

func SparklineDim(t *theme.Theme, b *MetricBuffer, width int, bg lipgloss.Style) string {
	return metricSpark(t, b, width, bg, true, false)
}

func SparklineFull(t *theme.Theme, b *MetricBuffer, width int, bg lipgloss.Style) string {
	return metricSpark(t, b, width, bg, false, true)
}

func metricSpark(t *theme.Theme, b *MetricBuffer, width int, bg lipgloss.Style, dim, full bool) string {
	width = max(2, width)
	if b == nil || b.Series == nil {
		return bg.Foreground(t.P.Dim).Render(strings.Repeat("·", width))
	}
	now := time.Now().Truncate(5 * time.Second)
	dim = dim || b.Series.Latest.Status(now) != metrics.Available
	cacheKey := sparkKey{series: b.Series, revision: b.Series.Revision, width: width, dim: dim, full: full, memory: b.Memory, placeholder: len(b.Series.Points) < 2}
	// Only full charts extend the time axis beyond the latest observation.
	if full {
		cacheKey.bucket = now.Unix()
	}
	if b.cacheKey == cacheKey && b.cacheTheme == t && b.cacheBG == bg.GetBackground() {
		return b.cached
	}
	b.cacheKey, b.cacheTheme, b.cacheBG = cacheKey, t, bg.GetBackground()
	if cacheKey.placeholder {
		b.cached = bg.Foreground(t.P.Dim).Render(strings.Repeat("·", width))
		return b.cached
	}
	points := b.Series.Points
	if !full && len(points) > 2*width {
		points = points[len(points)-2*width:]
	}
	start, end := points[0].At, points[len(points)-1].At
	if full {
		end = maxTime(end, now)
	}
	ceiling := MetricCeiling(b.Series.Points, b.Memory)
	b.cached = RenderMetricChart(t, points, start, end, width, 1, b.Memory, false, dim, false, ceiling, bg)
	return b.cached
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
