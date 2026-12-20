package sections

import (
	"sort"

	"github.com/YunusAndreasson/safina/internal/tui/components"
)

// treeOrder sorts indices once per snapshot, without moving resource structs.
// Sorting before fuzzy ranking preserves the existing tie order. Keep the same
// sort.Slice algorithm as the full-row sorts, including its handling of equal
// keys; namespaces may contain identically named resources.
func treeOrder(n int, less func(int, int) bool) []int {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool { return less(order[i], order[j]) })
	return order
}

func filterTreeRows[T any](rows []T, query string, name func(*T) string, order []int) []T {
	if query == "" {
		if order == nil {
			return rows
		}
		if len(order) == 0 {
			return nil
		}
		out := make([]T, len(order))
		for i, index := range order {
			out[i] = rows[index]
		}
		return out
	}
	index := func(i int) int {
		if order == nil {
			return i
		}
		return order[i]
	}
	matches := components.FuzzyMatchIter(query, func(yield func(string) bool) {
		for i := range rows {
			if !yield(name(&rows[index(i)])) {
				return
			}
		}
	})
	out := make([]T, len(matches))
	for i, match := range matches {
		out[i] = rows[index(match)]
	}
	return out
}
