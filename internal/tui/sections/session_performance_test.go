package sections

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/YunusAndreasson/safina/internal/k8s"
	"github.com/YunusAndreasson/safina/internal/metrics"
	"github.com/YunusAndreasson/safina/internal/tui/keys"
	"github.com/YunusAndreasson/safina/internal/tui/theme"
	"github.com/YunusAndreasson/safina/internal/tui/tuictx"
)

// Measure an already busy pane. Include formatting, viewport and indicator
// rendering for each read, including the cost of crossing retention limits.
func BenchmarkLiveLogs(b *testing.B) {
	for _, mode := range []string{"follow", "wrap", "paused", "filtered"} {
		b.Run(mode, func(b *testing.B) {
			c := tuictx.New(theme.Default(), keys.Default(), nil, nil)
			b.Cleanup(c.Cancel)
			l := NewLogs(c)
			l.SetPaneSize(116, 30)
			chunk := strings.Repeat("2026-11-07T12:34:56.123Z INFO request completed status=200 duration=12ms\n", 7) +
				"2026-11-07T12:34:56.123Z ERROR upstream timeout trace=0d32b13c namespace=storefront service=checkout-api url=/api/v2/orders/12045\n"
			if mode == "filtered" {
				l.filter.Restore("error")
			}
			l.Append(strings.Repeat(chunk, 625))
			switch mode {
			case "paused":
				l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp}, c)
			case "wrap":
				l.Update(tea.KeyPressMsg{Code: 'w', Text: "w"}, c)
			}
			b.ReportAllocs()
			for b.Loop() {
				l.Append(chunk)
				l.SetPaneSize(116, 30)
				_ = l.Body(c)
				_ = l.Indicators(c)
			}
		})
	}
}

// Simulate repeated reads of a multi-namespace pod list with active metrics.
// Keep selection away from the top so scrolling shifts the visible window.
func BenchmarkPodSession(b *testing.B) {
	for _, action := range []string{"scroll", "resize", "refresh", "filter"} {
		b.Run(action, func(b *testing.B) {
			c := tuictx.New(theme.Default(), keys.Default(), nil, nil)
			b.Cleanup(c.Cancel)
			tr := NewTree(c)
			tr.Focused = true
			pods := cachePods(2000)
			now := time.Now()
			for i := range pods {
				p := &pods[i]
				p.Name = fmt.Sprintf("%s-eu-payments-service-6bf75dfbbc-%05d", []string{"checkout", "billing", "worker", "ledger"}[i%4], i)
				p.NodeName = fmt.Sprintf("pool-a-workers-eu-north-1-%03d", i%40)
				p.IP = fmt.Sprintf("10.42.%d.%d", i/250, i%250+1)
				p.Metrics = metrics.Reading{State: metrics.Available, SourceAt: now, CPU: p.CPU, Memory: p.Memory}
			}
			ch := &Children{Kind: k8s.KindPod, Pods: pods}
			tr.SetChildren(tr.Path(), ch)
			tr.cursor = 500
			tr.View(c, 128, 36)
			widths := []int{80, 128, 172, 240}
			queries := []string{"c", "ch", "che", "chec", "check", "checkout", "check", "ch", ""}
			b.ReportAllocs()
			n := 0
			for b.Loop() {
				w, h := 128, 36
				switch action {
				case "scroll":
					tr.cursor = 500 + n%500
				case "resize":
					w = widths[n%len(widths)]
					h = w / 4
				case "refresh":
					now = now.Add(time.Second)
					for i := range pods {
						pods[i].Metrics.SourceAt = now
						pods[i].Metrics.CPU++
					}
					tr.SetChildren(tr.Path(), ch)
				case "filter":
					tr.filter.Restore(queries[n%len(queries)])
				}
				_ = tr.View(c, w, h)
				n++
			}
		})
	}
}

// The parent sizes the pane on every frame, even when only the cursor moves.
func BenchmarkEventHistory(b *testing.B) {
	for _, wrap := range []bool{false, true} {
		b.Run(fmt.Sprintf("wrap=%t", wrap), func(b *testing.B) {
			c := tuictx.New(theme.Default(), keys.Default(), nil, nil)
			b.Cleanup(c.Cancel)
			e := NewEvents(c)
			e.SetPaneSize(116, 30)
			rows := make([]k8s.EventInfo, 250)
			for i := range rows {
				rows[i] = k8s.EventInfo{Type: "Warning", Reason: "FailedScheduling", Count: int32(i + 1), Age: "5m", Message: fmt.Sprintf("0/8 nodes are available: 3 insufficient memory, 5 insufficient cpu for pod payments-api-5f6976977f-%05d", i)}
			}
			e.SetItems(rows, nil)
			if wrap {
				e.Update(tea.KeyPressMsg{Code: 'w', Text: "w"}, c)
			}
			b.ReportAllocs()
			n := 0
			for b.Loop() {
				key := tea.KeyDown
				if n%320 >= 160 {
					key = tea.KeyUp
				}
				e.Update(tea.KeyPressMsg{Code: key}, c)
				e.SetPaneSize(116, 30)
				_ = e.Body(c)
				n++
			}
		})
	}
}
