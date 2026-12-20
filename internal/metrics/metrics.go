// Package metrics holds bounded, session-local resource observations.
package metrics

import (
	"container/heap"
	"time"

	"k8s.io/apimachinery/pkg/types"
)

const (
	Available    = "available"
	Unavailable  = "unavailable"
	Partial      = "partial"
	Forbidden    = "forbidden"
	Unsupported  = "unsupported"
	Invalid      = "invalid"
	MaxPoints    = 262144
	MaxResources = 2048
	PerResource  = 4320
	Retention    = 6 * time.Hour
)

type Reading struct {
	CPU, Memory                                int64
	SourceAt                                   time.Time
	Window                                     time.Duration
	State                                      string
	Covered, Expected                          int
	Fingerprint                                uint64
	ContainerNames                             string
	CPURequest, CPULimit, MemRequest, MemLimit int64
}

func (r Reading) Valid() bool             { return r.State == Available }
func (r Reading) GapAfter() time.Duration { return max(30*time.Second, 2*r.Window) }
func (r Reading) Stale(now time.Time) bool {
	return !r.SourceAt.IsZero() && now.Sub(r.SourceAt) > max(time.Minute, 2*r.Window)
}

func (r Reading) Status(now time.Time) string {
	if r.State == "" {
		return Unavailable
	}
	if r.Valid() && r.Stale(now) {
		return "stale"
	}
	return r.State
}

type Point struct {
	At time.Time
	Reading
}
type (
	Key struct {
		Cluster, Kind, Namespace, Name string
		UID                            types.UID
	}
	Series struct {
		Key             Key
		Points          []Point
		backing         []Point // original slice while Points advances through a rolling window
		Latest          Point
		Revision        uint64
		LastSeen        time.Time
		lastSource      time.Time
		lastFingerprint uint64
		heapIndex       int
	}
)

func (s *Series) Window(start, end time.Time) []Point {
	if s == nil {
		return nil
	}
	lo, hi := 0, len(s.Points)
	for lo < hi && s.Points[lo].At.Before(start) {
		lo++
	}
	for hi > lo && s.Points[hi-1].At.After(end) {
		hi--
	}
	return s.Points[lo:hi]
}

type Store struct {
	Series    map[Key]*Series
	Protected Key
	count     int
	oldest    seriesHeap
}

func (s *Store) Reset() { *s = Store{} }
func (s *Store) Add(key Key, r Reading, now time.Time) *Series {
	if s.Series == nil {
		s.Series = make(map[Key]*Series)
	}
	series := s.Series[key]
	if series == nil {
		series = &Series{Key: key, heapIndex: -1}
		s.Series[key] = series
	}
	series.LastSeen = now
	if s.oldest != nil {
		if series.heapIndex < 0 {
			heap.Push(&s.oldest, series)
		} else {
			heap.Fix(&s.oldest, series.heapIndex)
		}
	}
	// Repeated source samples update freshness/coverage, but not the time axis.
	duplicate := len(series.Points) > 0 && series.Latest.Reading == r
	if r.Valid() && !r.SourceAt.IsZero() && r.SourceAt.Equal(series.lastSource) && r.Fingerprint == series.lastFingerprint {
		duplicate = true
	}
	if series.Latest.Reading != r {
		series.Revision++
	}
	if r.Valid() {
		series.lastSource, series.lastFingerprint = r.SourceAt, r.Fingerprint
	}
	series.Latest = Point{At: now, Reading: r}
	if !duplicate {
		series.appendPoint(series.Latest)
		s.count++
		series.Revision++
	}
	s.count -= series.trimBefore(now.Add(-Retention))
	if s.count > MaxPoints || len(s.Series) > MaxResources {
		s.evict(series)
	}
	return series
}

// Build the eviction index only when the store first reaches a limit.
// Thereafter each eviction costs O(log n) even during a large refresh.
func (s *Store) evict(current *Series) {
	if s.oldest == nil {
		s.oldest = make(seriesHeap, 0, len(s.Series))
		for _, v := range s.Series {
			v.heapIndex = len(s.oldest)
			s.oldest = append(s.oldest, v)
		}
		heap.Init(&s.oldest)
	}
	for s.count > MaxPoints || len(s.Series) > MaxResources {
		v := s.oldest[0]
		heap.Pop(&s.oldest)
		if v == current || v.Key == s.Protected {
			// At most two entries are exempt, well below either limit.
			defer heap.Push(&s.oldest, v)
			continue
		}
		s.count -= len(v.Points)
		delete(s.Series, v.Key)
	}
}

type seriesHeap []*Series

func (h seriesHeap) Len() int           { return len(h) }
func (h seriesHeap) Less(i, j int) bool { return h[i].LastSeen.Before(h[j].LastSeen) }
func (h seriesHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].heapIndex, h[j].heapIndex = i, j
}

func (h *seriesHeap) Push(x any) {
	v, ok := x.(*Series)
	if !ok || v == nil {
		panic("metrics heap requires a non-nil *Series")
	}
	v.heapIndex = len(*h)
	*h = append(*h, v)
}

func (h *seriesHeap) Pop() any {
	last := len(*h) - 1
	v := (*h)[last]
	(*h)[last] = nil
	*h = (*h)[:last]
	v.heapIndex = -1
	return v
}

// Keep Points contiguous for charts and window queries. Reclaim the
// expired prefix only when the tail runs out of space. If the prefix
// is tiny, let append grow once to avoid copying on every sample.
func (s *Series) appendPoint(p Point) {
	if len(s.Points) == cap(s.Points) && s.backing != nil {
		n := len(s.Points)
		if cap(s.backing)-n >= max(1, n/16) {
			buf := s.backing[:cap(s.backing)]
			copy(buf, s.Points)
			clear(buf[n:])
			s.Points = buf[:n]
		}
		s.backing = nil
	}
	s.Points = append(s.Points, p)
}

func (s *Series) trimBefore(cutoff time.Time) int {
	n := max(0, len(s.Points)-PerResource)
	for n < len(s.Points) && s.Points[n].At.Before(cutoff) {
		n++
	}
	if n == 0 {
		return 0
	}
	if s.backing == nil {
		s.backing = s.Points[:0]
	}
	clear(s.Points[:n])
	s.Points = s.Points[n:]
	s.Revision++
	return n
}

func (s *Store) Expire(now time.Time) {
	cutoff := now.Add(-Retention)
	for k, v := range s.Series {
		s.count -= v.trimBefore(cutoff)
		if k != s.Protected && now.Sub(v.LastSeen) > Retention {
			s.count -= len(v.Points)
			if s.oldest != nil {
				heap.Remove(&s.oldest, v.heapIndex)
			}
			delete(s.Series, k)
		}
	}
}
