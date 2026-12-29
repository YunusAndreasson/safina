package theme

import (
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/YunusAndreasson/safina/internal/tui/textw"
)

// Theme bundles a Palette with derived lipgloss styles. Components take a
// *Theme so a single switch recolors the whole app.
type Theme struct {
	P Palette

	// Selection / chrome
	Selected  lipgloss.Style
	ColHeader lipgloss.Style
	ErrLine   lipgloss.Style
	Modal     lipgloss.Style
	// ModalDanger frames a write waiting for its yes (Barbarossa mode, the
	// Shift keys). It is the only red frame in the app, so red around a
	// card always means one key from changing the cluster. Danger is its
	// title and commit key.
	ModalDanger  lipgloss.Style
	Danger       lipgloss.Style
	HelpKey      lipgloss.Style
	HelpDesc     lipgloss.Style
	FilterPrompt lipgloss.Style
	FilterText   lipgloss.Style

	// Typography helpers
	NameStrong lipgloss.Style // primary identifier (deployment / pod name)
	NameDim    lipgloss.Style // identifier in unfocused panel / non-selected row
	Meta       lipgloss.Style // namespace / age / counts

	// Inline helpers
	DimTxt   lipgloss.Style
	DimPad   lipgloss.Style
	Hint     lipgloss.Style // readable secondary text without padding
	Idle     lipgloss.Style // Hint + 1-cell horizontal padding — for use in framed loader / empty states
	GreenTxt lipgloss.Style
	CyanBold lipgloss.Style
	BlueBold lipgloss.Style
}

// Default builds the default theme.
func Default() *Theme { return New(TokyoNight()) }

// New builds a Theme from a Palette.
func New(p Palette) *Theme {
	t := &Theme{P: p}

	// Selection uses a saturated dark navy so the inner status colors
	// (red CrashLoopBackOff, green Running, …) keep their meaning instead of
	// fighting a bright background.
	t.Selected = lipgloss.NewStyle().Background(p.BlueDark).Foreground(p.FG).Bold(true)
	t.ColHeader = lipgloss.NewStyle().Background(p.BG).Foreground(p.Dim).Bold(true)
	t.ErrLine = lipgloss.NewStyle().Background(p.BG2).Foreground(p.Red).Bold(true).Padding(0, 1)
	t.Modal = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Blue).
		Background(p.BG2).
		Padding(1, 2)
	t.ModalDanger = t.Modal.BorderForeground(p.Red)
	t.Danger = lipgloss.NewStyle().Foreground(p.Red).Bold(true)
	t.HelpKey = lipgloss.NewStyle().Foreground(p.Blue).Bold(true)
	t.HelpDesc = lipgloss.NewStyle().Foreground(p.FGFade)
	t.FilterPrompt = lipgloss.NewStyle().Foreground(p.Pink).Bold(true)
	t.FilterText = lipgloss.NewStyle().Foreground(p.FG)

	t.NameStrong = lipgloss.NewStyle().Foreground(p.FG)
	t.NameDim = lipgloss.NewStyle().Foreground(p.FGFade)
	t.Meta = lipgloss.NewStyle().Foreground(p.FGFade)

	t.DimTxt = lipgloss.NewStyle().Foreground(p.Dim)
	t.DimPad = lipgloss.NewStyle().Foreground(p.Dim).Padding(0, 1)
	// Routine guidance stays upright: small terminal text must remain easy to scan.
	t.Hint = lipgloss.NewStyle().Foreground(p.FGFade)
	t.Idle = t.Hint.Padding(0, 1)
	t.GreenTxt = lipgloss.NewStyle().Foreground(p.Green).Bold(true)
	t.CyanBold = lipgloss.NewStyle().Foreground(p.Cyan).Bold(true)
	t.BlueBold = lipgloss.NewStyle().Foreground(p.Blue).Bold(true)

	return t
}

// ResourceKindColor accents only the type label, never the resource name or
// row. Cool hues distinguish families without borrowing health colors.
// Unknown/custom kinds stay neutral rather than suggesting a false category.
func (t *Theme) ResourceKindColor(kind string) color.Color {
	switch strings.ToLower(strings.ReplaceAll(kind, " ", "")) {
	case "deployment", "replicaset", "statefulset", "daemonset", "job", "cronjob", "pod", "container", "app", "workload":
		return t.P.Cyan
	case "service", "ingress", "ingressclass", "endpoints", "endpointslice", "networkpolicy", "gateway", "httproute":
		return t.P.Blue
	case "configmap", "secret", "persistentvolumeclaim", "persistentvolume", "storageclass", "serviceaccount", "role", "rolebinding", "clusterrole", "clusterrolebinding", "horizontalpodautoscaler", "hpa", "pvc", "pv":
		return t.P.Mauve
	default:
		return t.P.FGFade
	}
}

// StatusColor maps a Kubernetes status phase to a palette color.
func (t *Theme) StatusColor(s string) color.Color {
	switch s {
	case "Running", "Ready":
		return t.P.Green
	case "Pending", "ContainerCreating", "Init":
		return t.P.Yellow
	case "Failed", "CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "Error", "Terminating", "NotReady":
		return t.P.Red
	default:
		return t.P.FGFade
	}
}

// StatusGlyph renders the status indicator sized to fit at most maxW
// columns over the given row background style. We bake bg into every styled
// segment because helpers that emit only a foreground end with a `\x1b[0m`
// reset, and that reset would punch a hole in the row's selection / stripe
// background mid-cell — visible as a "the status never blends with the bar"
// glitch on selected rows.
//
// "Running" is the steady state for ~95% of pods — printing the word next
// to a green dot 50× in a list is pure noise. The dot already says "healthy";
// we suppress the label so the eye lands on outliers (Pending /
// CrashLoopBackOff / …) instantly. Same idea for "Ready" on nodes.
//
// Pass an empty (zero-value) lipgloss.Style for chrome that isn't on a row.
func (t *Theme) StatusGlyph(s string, maxW int, bg lipgloss.Style) string {
	col := t.StatusColor(s)
	fg := bg.Foreground(col)
	dot := fg.Render("●")
	if s == "Running" || s == "Ready" {
		// Calm-cluster suppression — same instinct apps' healthGlyphStyled
		// uses for HealthHealthy: a column full of green ●'s on a healthy
		// cluster reads as noise, not signal. When the caller asked for a
		// single-cell glyph (the inline pod/container H column), render
		// a blank space so only abnormal rows attract the eye. The wider
		// label-bearing variants (hotlist, nodes) still show "● Running"
		// because the row carries enough other context that the dot reads
		// as a label anchor, not redundancy.
		if maxW < 3 {
			return bg.Render(" ")
		}
		return dot
	}
	if maxW < 3 {
		return dot
	}
	labelW := maxW - 2 // "● " takes 2 cells
	label := s
	if textw.Width(label) > labelW {
		if labelW < 2 {
			return dot
		}
		label = ansi.Truncate(label, labelW, "…")
	}
	return dot + bg.Render(" ") + fg.Render(label)
}

// RowBg returns the alternating-row background style.
func (t *Theme) RowBg(idx int) lipgloss.Style {
	base := lipgloss.NewStyle().Padding(0, 0)
	if idx%2 == 1 {
		return base.Background(t.P.BGRow)
	}
	return base.Background(t.P.BG)
}

// RowBgFor returns the background style a row will paint for (idx, selected).
// Mirrors components.Row's internal computation so cell builders (status,
// ratio, etc.) can paint the same bg into their styled output.
func (t *Theme) RowBgFor(idx int, selected bool) lipgloss.Style {
	if selected {
		return t.Selected
	}
	return t.RowBg(idx)
}

// RestartCount renders an integer restart counter colored by severity over
// the given row background. Returns an empty (bg-filled) cell for n == 0:
// "is anything restarting?" is a binary scan question, and dim zeros across
// dozens of rows still pull the eye away from the real signal.
func (t *Theme) RestartCount(n int, bg lipgloss.Style) string {
	if n == 0 {
		return ""
	}
	s := strconv.Itoa(n)
	switch {
	case n < 3:
		return bg.Foreground(t.P.FG).Render(s)
	case n < 10:
		return bg.Foreground(t.P.Yellow).Bold(true).Render(s)
	default:
		return bg.Foreground(t.P.Red).Bold(true).Render(s)
	}
}

// Age renders an age string in a uniform muted style on the given row bg.
func (t *Theme) Age(s string, bg lipgloss.Style) string {
	return bg.Foreground(t.P.FGFade).Render(s)
}

// Meta renders a generic muted cell on the given row bg — the bg-aware
// counterpart to t.Meta.Render(). Use for namespace, age, image, etc.
func (t *Theme) MetaOn(s string, bg lipgloss.Style) string {
	return bg.Foreground(t.P.FGFade).Render(s)
}

// UtilColor maps a [0,1] utilization fraction to the same green/yellow/red
// gradient the inline sparkline uses (sparkColor in components.Sparkline).
// Used to colorize the numeric percentage that sits next to a node or pool
// row's sparkline — so a 92% CPU row reads red on both halves of the cell
// instead of red sparkline + flat-dim "92%". Single source of truth for
// the utilization band thresholds.
func (t *Theme) UtilColor(frac float64) color.Color {
	switch {
	case frac < 0.50:
		return t.P.Green
	case frac < 0.80:
		return t.P.Yellow
	default:
		return t.P.Red
	}
}

// NameStrongOn renders a primary identifier (deployment / pod / node name)
// over the given row bg.
func (t *Theme) NameStrongOn(s string, bg lipgloss.Style) string {
	return bg.Foreground(t.P.FG).Render(s)
}

// FocusGradient returns an n-cell color gradient used by focused panel
// borders, anchored on `base`. Brand-color anchors (Blue/Cyan/Pink) blend
// Blue → base → Pink so every focused panel paints the same luminous
// trichromatic arc — the unmistakable Charm signature. Warning anchors
// (Yellow/Red) collapse to a flat run so a state signal (yellow=needs-input,
// red=error) isn't muddied by surrounding hues.
//
// The gradient is computed in CIELAB by lipgloss.Blend1D for perceptually
// even steps; downsamples gracefully to 256-color terminals.
func (t *Theme) FocusGradient(base color.Color, n int) []color.Color {
	if n < 1 {
		n = 1
	}
	if base == t.P.Yellow || base == t.P.Red {
		out := make([]color.Color, n)
		for i := range out {
			out[i] = base
		}
		return out
	}
	return lipgloss.Blend1D(n, t.P.Blue, base, t.P.Pink)
}

// Divider renders a cyan modal title between muted horizontal rules.
func (t *Theme) Divider(title string, width int) string {
	inner := t.CyanBold.Render(strings.TrimSpace(title))
	innerW := textw.Width(inner)
	if width <= innerW+2 {
		return inner
	}
	half := (width - innerW - 2) / 2
	rule := t.DimTxt.Render(strings.Repeat("─", half))
	return rule + " " + inner + " " + rule
}
