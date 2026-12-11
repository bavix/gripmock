package stuber

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSimilarSnapshotCaching(t *testing.T) {
	t.Parallel()

	storage := newStorage()
	position := storage.pos(storage.id("svc"), storage.id("M"))

	first := storage.globalSimilarSnapshot(position)
	require.Same(t, first, storage.globalSimilarSnapshot(position))

	global := &Stub{
		ID: uuid.UUID{15: 1}, Service: "svc", Method: "M",
		Input: InputData{Equals: map[string]any{"value": "global"}},
	}
	storage.upsert(global)
	second := storage.globalSimilarSnapshot(position)
	require.NotSame(t, first, second)
	require.Contains(t, second.groups[0].stubs, global)

	storage.del(global.ID)
	third := storage.globalSimilarSnapshot(position)
	require.NotSame(t, second, third)
	require.Empty(t, third.groups)

	sessionStub := &Stub{
		ID: uuid.UUID{15: 2}, Service: "svc", Method: "M", Session: "s1",
		Input: InputData{Equals: map[string]any{"value": "session"}},
	}
	storage.upsert(sessionStub)
	require.Same(t, third, storage.globalSimilarSnapshot(position))
	storage.delBySession("s1")
	require.Same(t, third, storage.globalSimilarSnapshot(position))

	version := storage.similar.currentVersion()
	storage.similar.invalidate(position)
	storage.similar.storeIfUnchanged(position, version, first)
	require.NotSame(t, first, storage.globalSimilarSnapshot(position))

	storage.clear()
	cleared := storage.globalSimilarSnapshot(position)
	require.NotSame(t, third, cleared)
	require.Empty(t, cleared.groups)
}

func TestBestSimilarStubUsesGlobalSnapshot(t *testing.T) {
	t.Parallel()

	s := newSearcher()
	query := Query{
		Service: "svc", Method: "M",
		Input: []map[string]any{{"value": "request"}},
	}
	s.upsert(&Stub{
		ID: uuid.UUID{15: 1}, Service: query.Service, Method: query.Method,
		Input: InputData{Equals: map[string]any{"value": "stored"}},
	})

	require.NotNil(t, s.bestSimilarStub(query))
	positions, err := s.storage.posByPN(query.Service, query.Method)
	require.NoError(t, err)

	position := positions[0]

	first := s.storage.globalSimilarSnapshot(position)
	require.NotEmpty(t, first.groups)
	require.NotNil(t, s.bestSimilarStub(query))
	require.Same(t, first, s.storage.globalSimilarSnapshot(position))
}

func TestBestGlobalSimilarSkipsWorseTiers(t *testing.T) {
	t.Parallel()

	const count = 10_000

	query, snapshot := largeSimilarTierFixture(count)
	require.Len(t, snapshot.groups, 2)

	var betterTierCalls, worseTierCalls int

	best := func(stub *Stub) bool {
		if len(stub.Input.Equals) == 2 {
			betterTierCalls++
		} else {
			worseTierCalls++
		}

		return true
	}

	got := newSearcher().bestGlobalSimilar(query, snapshot, best)
	require.Contains(t, snapshot.groups[0].stubs, got.stub)
	require.Positive(t, betterTierCalls)
	require.Zero(t, worseTierCalls)
}

func TestBestGlobalSimilarFallsThrough(t *testing.T) {
	t.Parallel()

	query, snapshot := largeSimilarTierFixture(10_000)
	worseTierWinner := snapshot.groups[1].stubs[0]

	got := newSearcher().bestGlobalSimilar(query, snapshot, func(stub *Stub) bool {
		return len(stub.Input.Equals) == 1
	})
	require.Same(t, worseTierWinner, got.stub)
}

func TestGroupWinnerSimpleGroupExaminesOneMember(t *testing.T) {
	t.Parallel()

	group := simpleWinnerTestGroup(10_000)
	calls := 0
	got := newSearcher().groupWinner(Query{}, group, 1, func(*Stub) bool {
		calls++

		return true
	})

	require.Same(t, group.stubs[0], got.stub)
	require.Equal(t, 1, calls)
}

func TestGroupWinnerSimpleGroupSkipsIneligibleLeaders(t *testing.T) {
	t.Parallel()

	group := simpleWinnerTestGroup(10_000)
	calls := 0
	got := newSearcher().groupWinner(Query{}, group, 1, func(*Stub) bool {
		calls++

		return calls > 5
	})

	require.Same(t, group.stubs[5], got.stub)
	require.Equal(t, 6, calls)
}

func TestGroupWinnerScoresNonSimpleGroup(t *testing.T) {
	t.Parallel()

	query := Query{Input: []map[string]any{{"value": "request"}}}

	group := &similarGroup{fields: 1}

	for i := range 100 {
		group.stubs = append(group.stubs, &Stub{
			ID: uuid.New(), Priority: i,
			Input: InputData{Contains: map[string]any{"value": "stored"}},
		})
	}

	group.rep = group.stubs[0]
	calls := 0
	eligible := func(*Stub) bool {
		calls++

		return true
	}
	searcher := newSearcher()
	got := searcher.groupWinner(query, group, searcher.calcSpecificity(group.rep, query), eligible)
	want := exhaustiveSimilarCandidate(searcher, query, group.stubs)

	require.Equal(t, len(group.stubs), calls)
	require.Same(t, want.stub, got.stub)
}

func simpleWinnerTestGroup(count int) *similarGroup {
	group := &similarGroup{fields: 1, simple: true}
	for i := range count {
		group.stubs = append(group.stubs, &Stub{
			ID:       uuid.New(),
			Priority: count - i,
			Input:    InputData{Equals: map[string]any{"value": "stored"}},
		})
	}

	group.rep = group.stubs[0]

	return group
}

func largeSimilarTierFixture(count int) (Query, *similarSnapshot) {
	query := Query{Input: []map[string]any{{"a": "x", "b": "y"}}}

	bucket := make([]*Stub, 0, count*2)

	for i := range count {
		bucket = append(bucket, &Stub{
			ID:       uuid.New(),
			Priority: i,
			Input:    InputData{Equals: map[string]any{"a": "stored", "b": "stored"}},
		})
	}

	for i := range count {
		bucket = append(bucket, &Stub{
			ID:       uuid.New(),
			Priority: count - i,
			Input:    InputData{Equals: map[string]any{"a": "stored"}},
		})
	}

	return query, buildSimilarSnapshot(bucket)
}

func TestSessionStubsReturnsDetachedSessionBucket(t *testing.T) {
	t.Parallel()

	storage := newStorage()
	global := &Stub{ID: uuid.New(), Service: "svc", Method: "M"}
	first := &Stub{ID: uuid.New(), Service: "svc", Method: "M", Session: "s1"}
	second := &Stub{ID: uuid.New(), Service: "svc", Method: "M", Session: "s2"}
	storage.upsert(global, first, second)

	position := storage.pos(storage.id("svc"), storage.id("M"))

	snapshot := storage.sessionStubs([]uint64{position}, "s1")
	require.Equal(t, []*Stub{first}, snapshot)

	replacement := *first
	replacement.Priority = 5
	storage.upsert(&replacement)
	require.Equal(t, []*Stub{first}, snapshot)
	require.Empty(t, storage.sessionStubs([]uint64{position}, ""))
}
