package history

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// holdWriteLock takes the logbook's write lock the way another Safina in the
// middle of a slow write does, and returns what lets go of it. The store's own
// wait is cut from five seconds so that the test need not sit through it.
func holdWriteLock(t *testing.T, s *Store) (release func()) {
	t.Helper()
	_, err := s.db.ExecContext(t.Context(), "PRAGMA busy_timeout=20")
	require.NoError(t, err)
	other, err := sql.Open("sqlite", "file:"+filepath.Join(s.Directory(), databaseName)+"?_txlock=immediate")
	require.NoError(t, err)
	t.Cleanup(func() { _ = other.Close() })
	tx, err := other.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	return func() { require.NoError(t, tx.Rollback()) }
}

func recordedActions(t *testing.T, s *Store) []string {
	t.Helper()
	got, err := Query(s.Directory(), Filter{Session: s.session})
	require.NoError(t, err)
	actions := make([]string, 0, len(got.Records))
	for _, r := range got.Records {
		require.False(t, r.CoverageGap, "nothing was lost, so %q must not claim a gap", r.Action)
		actions = append(actions, r.Action)
	}
	return actions
}

func TestRecordsMadeWhileTheLogbookIsLockedAreSavedWithTheNextOne(t *testing.T) {
	s := testStore(t)
	release := holdWriteLock(t, s)
	require.Empty(t, s.Append(Record{Action: "scale"}), "an ID means the record is on disk")
	require.Empty(t, s.Append(Record{Action: "restart"}))
	require.Contains(t, s.Health(), "not saved yet: 2", "what is not on disk yet stays visible")
	release()

	require.NotEmpty(t, s.Append(Record{Action: "rollback"}))
	require.Equal(t, []string{"session", "scale", "restart", "rollback"}, recordedActions(t, s))
	require.Empty(t, s.Health())
}

func TestCloseSavesRecordsMadeWhileTheLogbookWasLocked(t *testing.T) {
	s := testStore(t)
	release := holdWriteLock(t, s)
	require.Empty(t, s.Append(Record{Action: "scale"}))
	release()
	require.NoError(t, s.Close())
	require.Equal(t, []string{"session", "scale", "session"}, recordedActions(t, s))
}

func TestCloseReportsRecordsItCouldNotSave(t *testing.T) {
	s := testStore(t)
	holdWriteLock(t, s)
	require.Empty(t, s.Append(Record{Action: "scale"}))
	require.ErrorContains(t, s.Close(), "Logbook incomplete")
}

func TestRecordsWaitingForTheLogbookAreBounded(t *testing.T) {
	s := testStore(t)
	holdWriteLock(t, s)
	s.waiting = make([]encodedRecord, maxWaiting)
	require.Empty(t, s.Append(Record{Action: "scale"}))
	require.Len(t, s.waiting, maxWaiting)
	require.Contains(t, s.Health(), "Logbook incomplete", "a record that is not kept is a loss, and says so")
}
