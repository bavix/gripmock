package stuber

import (
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const similarLegacyScanLimit = 1000

type similarConversionCounter struct {
	calls *int
}

func (v similarConversionCounter) String() string {
	*v.calls += 1

	return "actual"
}

func TestSimilarSkipsStructurallyDominatedScores(t *testing.T) {
	t.Parallel()

	for _, dominance := range []string{"specificity", "field_count"} {
		for _, order := range []string{"first", "last"} {
			t.Run(dominance+"/"+order, func(t *testing.T) {
				t.Parallel()

				calls := 0
				value := similarConversionCounter{calls: &calls}
				query := Query{Input: []map[string]any{{"value": value, "extra": "actual"}}}
				winner := &Stub{ID: uuid.UUID{15: 1}, Input: InputData{Equals: map[string]any{
					"value": value, "extra": "different",
				}}}

				loser := &Stub{ID: uuid.UUID{15: 2}, Priority: 100, Input: InputData{Matches: map[string]any{
					"value": "^different$",
				}}}
				if dominance == "field_count" {
					loser.Input.Matches["extra"] = "different"
					loser.Input.Matches["absent"] = "different"
				}

				stubs := []*Stub{winner, loser}
				if order == "last" {
					slices.Reverse(stubs)
				}

				best := newSearcher().bestSimilarCandidate(query, stubs)
				require.Same(t, winner, best.stub)
				require.Zero(t, calls, "a dominated candidate must not stringify request values for scoring")
			})
		}
	}
}

func TestSimilarPruningPreservesLegacyWinners(t *testing.T) {
	t.Parallel()

	for _, matcher := range []string{"equals", "nested", "regex"} {
		for _, layout := range []string{"homogeneous", "winner_first", "winner_last"} {
			t.Run(matcher+"/"+layout, func(t *testing.T) {
				t.Parallel()

				query, stubs := similarBenchmarkFixture(matcher, layout)

				winner := stubs[0]
				if layout == "winner_last" {
					winner = stubs[len(stubs)-1]
				}

				s := newSearcher()
				best := s.bestSimilarCandidate(query, stubs)
				require.Same(t, winner, best.stub)
				slices.Reverse(stubs)
				best = s.bestSimilarCandidate(query, stubs)
				require.Same(t, winner, best.stub)

				s.upsert(stubs...)
				require.Same(t, winner, s.bestSimilarStub(query))
			})
		}
	}
}

func TestSimilarSearchIncludesCandidatesBeyondLegacyLimit(t *testing.T) {
	t.Parallel()

	query, stubs := similarBenchmarkFixture("equals", "homogeneous")
	outside := &Stub{
		ID: uuid.UUID{15: 1}, Service: query.Service, Method: query.Method,
		Input: InputData{Equals: map[string]any{"value": "expected", "extra": "different"}},
	}
	stubs = append(stubs, outside)

	s := newSearcher()
	require.Same(t, outside, s.bestSimilarCandidate(query, stubs).stub)
	s.upsert(stubs...)
	require.Same(t, outside, s.bestSimilarStub(query))
}

func TestSimilarPruningPreservesEligibleSequence(t *testing.T) {
	t.Parallel()

	query, stubs := similarBenchmarkFixture("equals", "winner_first")
	query.Session = "tenant"
	stubs[0].Options.Times = 1
	winner := *stubs[0]
	winner.ID = uuid.UUID{13: 2}
	winner.Options.Times = 0
	foreign := winner
	foreign.ID = uuid.UUID{13: 3}
	foreign.Session = "other"
	foreign.Priority = 100
	stubs = append(stubs, &winner, &foreign)
	s := newSearcher()
	s.stubCallCount[callCountKey{id: stubs[0].ID, session: query.Session}] = 1
	s.upsert(stubs...)

	require.Same(t, exhaustiveSimilarCandidate(s, query, stubs).stub, s.bestSimilarCandidate(query, stubs).stub)
	availableSeq, err := s.storage.findAllAvailable(query.Service, query.Method, query.Session)
	require.NoError(t, err)

	var eligible []*Stub

	for stub := range availableSeq {
		if s.isVisibleAndNotExhausted(stub, query.Session) {
			eligible = append(eligible, stub)
		}
	}

	require.Same(t, exhaustiveSimilarCandidate(s, query, eligible).stub, s.bestSimilarStub(query))
}

func TestSimilarPruningMatchesLegacyComparator(t *testing.T) {
	t.Parallel()

	stubs := similarComparatorFixture()
	s := newSearcher()

	for messages := range 4 {
		query := Query{Input: make([]map[string]any, messages)}
		for i := range query.Input {
			query.Input[i] = map[string]any{"value": "item-3", "extra": "actual"}
		}

		for round := range 10 {
			for i := range stubs {
				j := (i*17 + round*3) % len(stubs)
				stubs[i], stubs[j] = stubs[j], stubs[i]
			}

			require.Equal(t, legacySimilarCandidate(s, query, stubs), s.bestSimilarCandidate(query, stubs))
		}
	}
}

func similarComparatorFixture() []*Stub {
	stubs := make([]*Stub, 128)

	for i := range stubs {
		fields := map[string]any{"value": fmt.Sprintf("item-%d", i%7), "extra": "different"}
		if i%3 == 0 {
			fields["absent"] = "different"
		}

		stub := &Stub{ID: uuid.UUID{14: 1, 15: byte(i)}, Priority: (i*13)%21 - 10}
		switch i % 7 {
		case 0:
			stub.Input.Equals = fields
		case 1:
			stub.Input.Contains = fields
		case 2:
			stub.Input.Matches = fields
		case 3:
			stub.Input.Glob = fields
		case 4:
			stub.Input.AnyOf = []AnyOfElement{{Equals: fields}, {Matches: fields}}
		case 5:
			stub.Inputs = []InputData{{Matches: fields}}
		case 6:
			stub.Inputs = []InputData{{Equals: fields}, {Contains: fields}}
		}

		stubs[i] = stub
	}

	return stubs
}

func legacySimilarCandidate(s *searcher, query Query, stubs []*Stub) similarCandidate {
	var best similarCandidate

	for _, stub := range stubs[:min(len(stubs), similarLegacyScanLimit)] {
		candidate := s.buildSimilarCandidateFromRanked(stub, s.rankedMatchFor(query, stub))
		if betterSimilar(best, candidate) {
			best = candidate
		}
	}

	return best
}

func exhaustiveSimilarCandidate(s *searcher, query Query, stubs []*Stub) similarCandidate {
	var best similarCandidate

	for _, stub := range stubs {
		candidate := s.buildSimilarCandidateFromRanked(stub, s.rankedMatchFor(query, stub))
		if betterSimilar(best, candidate) {
			best = candidate
		}
	}

	return best
}
