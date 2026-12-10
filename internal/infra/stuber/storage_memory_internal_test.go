package stuber

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestEqualsIndexPostingsFollowMutations(t *testing.T) {
	t.Parallel()

	s := newStorage()
	first := &Stub{
		ID: uuid.New(), Service: "svc", Method: "M",
		Input: InputData{Equals: map[string]any{"tenant": "acme", "kind": "order"}},
	}
	second := &Stub{
		ID: uuid.New(), Service: "svc", Method: "M",
		Input: InputData{Equals: map[string]any{"tenant": "acme", "kind": "order"}},
	}
	session := &Stub{
		ID: uuid.New(), Service: "svc", Method: "M", Session: "s1",
		Input: InputData{Equals: map[string]any{"tenant": "acme", "kind": "order"}},
	}
	s.upsert(first, second, session)

	query := map[string]any{"tenant": "acme", "kind": "order"}
	require.ElementsMatch(t, []uuid.UUID{first.ID, second.ID, session.ID}, storageIndexCandidateIDs(t, s, query))

	updated := &Stub{
		ID: first.ID, Service: "svc", Method: "M",
		Input: InputData{Equals: map[string]any{"tenant": "acme", "region": "west"}},
	}
	s.upsert(updated)
	require.ElementsMatch(t, []uuid.UUID{second.ID, session.ID}, storageIndexCandidateIDs(t, s, query))
	require.ElementsMatch(t, []uuid.UUID{updated.ID}, storageIndexCandidateIDs(t, s, map[string]any{"tenant": "acme", "region": "west"}))

	require.Equal(t, 1, s.del(second.ID))
	require.ElementsMatch(t, []uuid.UUID{session.ID}, storageIndexCandidateIDs(t, s, query))
	require.Equal(t, 1, s.delBySession("s1"))
	require.Empty(t, storageIndexCandidateIDs(t, s, query))
}

func storageIndexCandidateIDs(t *testing.T, s *storage, query map[string]any) []uuid.UUID {
	t.Helper()

	indexes, err := s.posByPN("svc", "M")
	require.NoError(t, err)

	candidates, ok := s.indexedCandidates(indexes, query)
	require.True(t, ok)

	ids := make([]uuid.UUID, len(candidates))
	for i, candidate := range candidates {
		ids[i] = candidate.ID
	}

	return ids
}

func BenchmarkLoadDuplicateHeavyStubs500k(b *testing.B) {
	const (
		count      = 500_000
		valueCount = 64
	)

	stubs := make([]*Stub, count)
	for i := range stubs {
		stubs[i] = &Stub{
			ID: uuid.New(), Service: "bench.Service", Method: "DuplicateHeavy",
			Input: InputData{Equals: map[string]any{"key": fmt.Sprintf("value-%02d", i%valueCount)}},
		}
	}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		s := newStorage()
		s.upsert(stubs...)
	}
}
