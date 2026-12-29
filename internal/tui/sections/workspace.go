package sections

import (
	"charm.land/lipgloss/v2"

	"github.com/YunusAndreasson/safina/internal/tui/components"
	"github.com/YunusAndreasson/safina/internal/tui/textw"
	"github.com/YunusAndreasson/safina/internal/tui/theme"
	"github.com/YunusAndreasson/safina/internal/tui/tuictx"
)

// WorkspaceTab enumerates the views of a resource page. Children (an app's
// pods, a pod's containers) and Details are the page's own surfaces; Logs,
// Events, YAML and Metrics are reading views of the same resource.
type WorkspaceTab int

const (
	WSTabDetails WorkspaceTab = iota
	WSTabChildren
	WSTabMetrics
	WSTabLogs
	WSTabEvents
	WSTabYaml
)

// Title is the tab's sentence-case name. The children tab is named by what
// the resource holds, so it needs the page's kind.
func (t WorkspaceTab) Title(focusKind string) string {
	switch t {
	case WSTabChildren:
		return ChildrenLabel(focusKind)
	case WSTabDetails:
		return "Details"
	case WSTabMetrics:
		return "Metrics"
	case WSTabLogs:
		return "Logs"
	case WSTabEvents:
		return "Events"
	case WSTabYaml:
		return "YAML"
	}
	return ""
}

// IsReading reports whether the tab is one of the reading views a state
// drives (and that must be reopened rather than merely shown).
func (t WorkspaceTab) IsReading() bool {
	return t == WSTabMetrics || t == WSTabLogs || t == WSTabEvents || t == WSTabYaml
}

// WSTabAvailability describes which tabs a resource page offers.
type WSTabAvailability struct {
	Children bool
	Metrics  bool
	Logs     bool
	Events   bool
	Yaml     bool
}

// AvailableTabs returns the page's tabs in order: what the resource
// holds first, then what it is, then how it behaves.
func AvailableTabs(a WSTabAvailability) []WorkspaceTab {
	var tabs []WorkspaceTab
	if a.Children {
		tabs = append(tabs, WSTabChildren)
	}
	tabs = append(tabs, WSTabDetails)
	if a.Logs {
		tabs = append(tabs, WSTabLogs)
	}
	if a.Events {
		tabs = append(tabs, WSTabEvents)
	}
	if a.Yaml {
		tabs = append(tabs, WSTabYaml)
	}
	if a.Metrics {
		tabs = append(tabs, WSTabMetrics)
	}
	return tabs
}

// IdlePlaceholder is the body fallback when a tab has no content yet
// (e.g. Logs tab is selected but no pod has been targeted, or a load
// hasn't landed). Centralised so all idle states share one register.
func IdlePlaceholder(t *theme.Theme, w, h int, message string) string {
	return components.IllustratedEmpty(t, w, h, components.BeaconArt, message, "")
}

// detailsSplitWidth is where Details has room for two columns: what the
// resource is on the left, what happened to it and what it touches on the
// right.
const detailsSplitWidth = 120

// RenderDetails lays out a resource page's Details tab in w × h cells. Facts
// and relationships get only the rows they need; recent events receive the
// rest, for readable messages. Connected records where it landed so clicks
// can find its rows.
func RenderDetails(c *tuictx.Ctx, w, h int, inspector *Inspector, activity *Activity, connected *Connected) string {
	if w >= detailsSplitWidth && h >= 8 {
		leftW := w * 11 / 20
		rightW := w - leftW
		connH := 3
		if connected.snap != nil {
			body := connected.renderBody(c, components.PanelContentWidth(rightW), h/2)
			connH = min(h/2, max(3, lipgloss.Height(body)+2))
		}
		// Events take the height they need and Connected follows them, so
		// the column reads as one list of sections rather than one pinned
		// to the top and one to the bottom.
		actH := h - connH
		if lines := lipgloss.Height(activity.renderBody(c, components.PanelContentWidth(rightW), actH)); lines+2 < actH {
			actH = lines + 2 // the title, the events, a row of air
			connH = h - actH
		}
		connected.PanelTop, connected.PanelLeft = actH, leftW
		right := textw.JoinVertical(lipgloss.Left, activity.View(c, rightW, actH), connected.View(c, rightW, connH))
		return textw.JoinHorizontal(lipgloss.Top, inspector.View(c, leftW, h), right)
	}
	connected.PanelLeft = 0
	if h < 6 {
		return inspector.View(c, w, h)
	}
	innerW := components.PanelContentWidth(w)
	if h < 9 {
		return textw.JoinVertical(lipgloss.Left, inspector.View(c, w, 3), activity.View(c, w, h-3))
	}
	connH := 3
	if connected.snap != nil {
		body := connected.renderBody(c, innerW, 3)
		connH = min(5, max(3, lipgloss.Height(body)+2))
	}
	activityMin := 3
	if h >= 11 {
		activityMin = 5
	}
	connH = min(connH, h-6)
	activityMin = min(activityMin, h-connH-3)
	inspH := 3
	if inspector.snap != nil {
		body := inspector.renderBody(c, innerW, 15)
		inspH = min(17, max(3, lipgloss.Height(body)+2))
	}
	inspH = min(inspH, h-connH-activityMin)
	actH := h - inspH - connH
	connected.PanelTop = inspH + actH
	return textw.JoinVertical(lipgloss.Left,
		inspector.View(c, w, inspH),
		activity.View(c, w, actH),
		connected.View(c, w, connH),
	)
}
