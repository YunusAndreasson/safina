package metrics

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestObservationsIdentityDedupAndExpiry(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var s Store
	k := Key{Cluster: "a", Kind: "Pod", Name: "api", UID: "old"}
	r := Reading{CPU: 0, State: Available, SourceAt: now}
	first := s.Add(k, r, now)
	s.Add(k, r, now.Add(5*time.Second))
	changed := r
	changed.CPULimit = 1000
	s.Add(k, changed, now.Add(10*time.Second))
	require.Len(t, first.Points, 1)
	assert.Equal(t, now, first.Points[0].At)
	assert.Equal(t, "available", first.Latest.Status(now))
	assert.Equal(t, "stale", first.Latest.Status(now.Add(61*time.Second)))
	k.UID = "new"
	second := s.Add(k, r, now)
	assert.NotSame(t, first, second)
	s.Expire(now.Add(Retention + 11*time.Second))
	assert.Empty(t, s.Series)
	assert.Zero(t, s.count)
	s.Reset()
	assert.Nil(t, s.Series)
}

func TestStoreBoundsAndProtectedSelection(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var s Store
	selected := Key{Name: "selected"}
	s.Protected = selected
	s.Add(selected, Reading{State: Available}, now)
	for i := range MaxResources + 100 {
		s.Add(Key{Name: strconv.Itoa(i)}, Reading{}, now.Add(time.Second))
	}
	assert.LessOrEqual(t, len(s.Series), MaxResources)
	assert.NotNil(t, s.Series[selected])
	// Exercise global sample bound with distinct source times and many resources.
	s.Reset()
	for i := range 70 {
		k := Key{Name: strconv.Itoa(i)}
		for j := range PerResource + 1 {
			at := now.Add(time.Duration(j) * time.Second)
			s.Add(k, Reading{SourceAt: at, State: Available}, at)
		}
		require.LessOrEqual(t, len(s.Series[k].Points), PerResource)
	}
	assert.LessOrEqual(t, s.count, MaxPoints)
	for _, v := range s.Series {
		assert.LessOrEqual(t, len(v.Points), PerResource)
	}
}

func BenchmarkStoreThousandResources(b *testing.B) {
	var s Store
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	keys := make([]Key, 1000)
	for i := range keys {
		keys[i] = Key{Name: strconv.Itoa(i)}
	}
	b.ResetTimer()
	for i := range b.N {
		at := now.Add(time.Duration(i) * 5 * time.Second)
		for _, k := range keys {
			s.Add(k, Reading{SourceAt: at, State: Available, CPU: 100}, at)
		}
		s.Expire(at)
	}
}

func BenchmarkStoreRefresh(b *testing.B) {
	for _, size := range []int{100, 10000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			keys := make([]Key, size)
			for i := range keys {
				keys[i] = Key{Kind: "Pod", Namespace: "shop", Name: strconv.Itoa(i)}
			}
			var s Store
			now := time.Now()
			b.ReportAllocs()
			for b.Loop() {
				now = now.Add(time.Second)
				for _, key := range keys {
					s.Add(key, Reading{State: Available, SourceAt: now}, now)
				}
				s.Expire(now)
			}
		})
	}
}

func TestEvictionTracksRefreshProtectionAndExpiry(t *testing.T) {
	var s Store
	now := time.Unix(0, 0)
	key := func(i int) Key { return Key{Name: strconv.Itoa(i)} }
	add := func(i int, at time.Time) { s.Add(key(i), Reading{}, at) }
	for i := range MaxResources + 1 {
		add(i, now.Add(time.Duration(i)*time.Second))
	}
	require.NotContains(t, s.Series, key(0))
	// Refresh the oldest entry and protect the next. An out-of-order
	// insertion must not evict itself, even though its timestamp is older.
	add(1, now.Add(time.Hour))
	s.Protected = key(2)
	add(-1, now)
	require.NotContains(t, s.Series, key(3))
	for _, i := range []int{-1, 1, 2} {
		require.Contains(t, s.Series, key(i))
	}
	s.Expire(now.Add(Retention + 59*time.Minute))
	require.Len(t, s.Series, 2)
	require.Len(t, s.oldest, 2)
	s.Protected = Key{}
	s.Expire(now.Add(2 * Retention))
	require.Empty(t, s.oldest)
	require.Empty(t, s.Series)
	require.Zero(t, s.count)
}

// Exercise rolling expiry with six hours of 15-second metrics-server samples.
func BenchmarkStoreRollingWindow(b *testing.B) {
	var store Store
	keys := make([]Key, 100)
	for i := range keys {
		keys[i] = Key{Kind: "Pod", Namespace: "shop", Name: strconv.Itoa(i)}
	}
	now := time.Unix(0, 0)
	refresh := func() {
		now = now.Add(15 * time.Second)
		for _, key := range keys {
			store.Add(key, Reading{State: Available, SourceAt: now}, now)
		}
		store.Expire(now)
	}
	for range int(Retention/(15*time.Second)) + 1 {
		refresh()
	}
	b.ReportAllocs()
	for b.Loop() {
		refresh()
	}
}

func TestRollingWindowPreservesOrderAndReleasesExpiredPoints(t *testing.T) {
	for _, step := range []time.Duration{time.Second, 15 * time.Second} {
		var store Store
		key := Key{Name: "api"}
		store.Protected = key
		start := time.Unix(0, 0)
		limit := min(PerResource, int(Retention/step)+1)
		for i := range 4 * limit {
			now := start.Add(time.Duration(i) * step)
			s := store.Add(key, Reading{State: Available, SourceAt: now, CPU: int64(i), ContainerNames: "api"}, now)
			store.Expire(now)
			if i%127 == 0 || i == 4*limit-1 {
				require.Equal(t, min(i+1, limit), store.count)
				require.Len(t, s.Points, store.count)
				for j, p := range s.Points {
					if p.CPU != int64(i+1-store.count+j) {
						t.Fatalf("point out of order at %d/%d", i, j)
					}
				}
			}
		}
		store.Expire(start.Add(8 * Retention))
		s := store.Series[key]
		require.Empty(t, s.Points)
		require.Zero(t, store.count)
		for _, p := range s.backing[:cap(s.backing)] {
			if p.ContainerNames != "" {
				t.Fatal("expired point still referenced")
			}
		}
		store.Add(key, Reading{State: Available, SourceAt: start.Add(9 * Retention)}, start.Add(9*Retention))
		require.Len(t, s.Points, 1)
	}
}
