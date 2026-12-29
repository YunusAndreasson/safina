package tui

import (
	"errors"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/YunusAndreasson/safina/internal/k8s"
	"github.com/YunusAndreasson/safina/internal/tui/sections"
)

// openDrainConfirm puts two nodes in the list, asks to drain the first and
// thinks better of it, then asks to drain the second. The count for the first
// is still on its way.
func openDrainConfirm(t *testing.T) *Model {
	t.Helper()
	m := shiftFooterModel(t)
	m.tree.SetChildren(m.tree.Path(), &sections.Children{Kind: k8s.KindNode, Nodes: []k8s.NodeInfo{
		{Name: "node-a", Schedulable: true}, {Name: "node-b", Schedulable: true},
	}})
	_, cmd := m.handleKey(keyMsg("D"))
	require.NotNil(t, cmd, "asking to drain counts the node's pods")
	require.Contains(t, ansi.Strip(m.render()), "node-a")
	m.handleKey(keyMsg("esc"))
	m.handleKey(keyMsg("down"))
	m.handleKey(keyMsg("D"))
	require.Equal(t, stateDrainConfirm, m.state)
	require.Equal(t, "node-b", m.nodeTarget.Name)
	return m
}

func TestDrainConfirmShowsOnlyItsOwnNodesPodCount(t *testing.T) {
	m := openDrainConfirm(t)
	m.Update(sections.PodsOnNodeMsg{Context: "demo", Node: "node-a", Count: 7})
	require.NotContains(t, ansi.Strip(m.render()), "evicts", "node-a's count must not show in node-b's confirm")

	m.Update(sections.PodsOnNodeMsg{Context: "staging", Node: "node-b", Count: 9})
	require.NotContains(t, ansi.Strip(m.render()), "evicts", "node-b of another cluster is another node")

	m.Update(sections.PodsOnNodeMsg{Context: "demo", Node: "node-b", Count: 3})
	require.Contains(t, ansi.Strip(m.render()), "node-b · evicts 3 pods")

	m.Update(sections.PodsOnNodeMsg{Context: "demo", Node: "node-a", Err: errors.New("timed out")})
	require.Contains(t, ansi.Strip(m.render()), "node-b · evicts 3 pods", "node-a's failure must not touch node-b's count")
	require.Empty(t, m.bannerMsg, "nobody is waiting for node-a's count any more")
}

func TestDrainConfirmSaysWhenThePodCountFailed(t *testing.T) {
	m := openDrainConfirm(t)
	m.Update(sections.PodsOnNodeMsg{Context: "demo", Node: "node-b", Err: errors.New("timed out")})
	out := ansi.Strip(m.render())
	require.NotContains(t, out, "evicts 0 pods", "a failed count is not zero pods")
	require.Contains(t, out, "node-b · pod count unknown")
	require.Contains(t, m.bannerMsg, "timed out")
	require.Equal(t, stateDrainConfirm, m.state, "the drain can still be confirmed")
}

// A drain keeps running after esc, so its end can come while the confirm
// flow already holds another node.
func TestFinishedDrainNamesTheNodeThatWasDrained(t *testing.T) {
	m := openDrainConfirm(t)
	m.drain.Reset("node-a", func() {})
	m.Update(sections.DrainProgressMsg{Event: k8s.DrainEvent{Phase: "done", Done: true}})
	require.Equal(t, "drained · node-a", m.bannerMsg)
}
