package stuber

import (
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

//nolint:funlen // Keep the parity scenarios beside their shared oracle setup.
func TestStorageSimilarMatchesExhaustiveOracle(t *testing.T) {
	t.Parallel()

	query := Query{
		Service: "svc",
		Method:  "M",
		Input:   []map[string]any{{"a": "request", "b": "request", "value": "request", "userName": "request"}},
	}

	newStub := func(id byte, priority int, input InputData) *Stub {
		return &Stub{
			ID:       uuid.UUID{15: id},
			Service:  query.Service,
			Method:   query.Method,
			Priority: priority,
			Input:    input,
		}
	}

	tests := []struct {
		name    string
		query   Query
		stubs   []*Stub
		exhaust []*Stub
		want    *Stub
	}{
		{
			name:  "priority order",
			query: query,
			stubs: []*Stub{
				newStub(1, 2, InputData{Equals: map[string]any{"value": "stored"}}),
				newStub(2, 9, InputData{Equals: map[string]any{"value": "other"}}),
			},
			want: newStub(2, 9, InputData{Equals: map[string]any{"value": "other"}}),
		},
		{
			name:  "UUID breaks priority ties",
			query: query,
			stubs: []*Stub{
				newStub(2, 4, InputData{Equals: map[string]any{"value": "second"}}),
				newStub(1, 4, InputData{Equals: map[string]any{"value": "first"}}),
			},
			want: newStub(1, 4, InputData{Equals: map[string]any{"value": "first"}}),
		},
		{
			name:  "exhausted highest priority falls through",
			query: query,
			stubs: []*Stub{
				{
					ID: uuid.UUID{15: 1}, Service: query.Service, Method: "M",
					Priority: 10, Options: StubOptions{Times: 1},
					Input: InputData{Equals: map[string]any{"value": "stored"}},
				},
				newStub(2, 5, InputData{Equals: map[string]any{"value": "other"}}),
			},
			exhaust: []*Stub{{ID: uuid.UUID{15: 1}}},
			want:    newStub(2, 5, InputData{Equals: map[string]any{"value": "other"}}),
		},
		{
			name: "exhausted structural winner falls through",
			query: Query{
				Service: query.Service, Method: query.Method,
				Input: []map[string]any{{"a": "request", "b": "request"}},
			},
			stubs: []*Stub{
				{
					ID: uuid.UUID{15: 1}, Service: query.Service, Method: "M",
					Options: StubOptions{Times: 1},
					Input:   InputData{Equals: map[string]any{"a": "stored", "b": "stored"}},
				},
				newStub(2, 1, InputData{Equals: map[string]any{"a": "stored"}}),
			},
			exhaust: []*Stub{{ID: uuid.UUID{15: 1}}},
			want:    newStub(2, 1, InputData{Equals: map[string]any{"a": "stored"}}),
		},
		{
			name:  "field count breaks specificity tie",
			query: query,
			stubs: []*Stub{
				newStub(1, 0, InputData{Equals: map[string]any{"a": "stored", "extra": "ignored"}}),
				newStub(2, 100, InputData{Equals: map[string]any{"a": "other"}}),
			},
			want: newStub(2, 100, InputData{Equals: map[string]any{"a": "other"}}),
		},
		{
			name:  "specificity precedes field count and score",
			query: query,
			stubs: []*Stub{
				newStub(1, 100, InputData{Equals: map[string]any{"a": "stored", "extra": "ignored"}}),
				newStub(2, -100, InputData{Equals: map[string]any{"a": "other", "b": "other"}}),
			},
			want: newStub(2, -100, InputData{Equals: map[string]any{"a": "other", "b": "other"}}),
		},
		{
			name:  "matcher families and stream shape",
			query: query,
			stubs: []*Stub{
				newStub(1, 1, InputData{Equals: map[string]any{"value": "stored"}}),
				newStub(2, 2, InputData{Contains: map[string]any{"value": "stored"}}),
				newStub(3, 3, InputData{Matches: map[string]any{"value": "^stored$"}}),
				newStub(4, 4, InputData{Glob: map[string]any{"value": "stored*"}}),
				newStub(5, 5, InputData{AnyOf: []AnyOfElement{{
					Equals: map[string]any{"value": "stored"},
				}}}),
				{
					ID: uuid.UUID{15: 6}, Service: "svc", Method: "M", Priority: 6,
					Headers: InputHeader{Equals: map[string]any{"x-mode": "stored"}},
					Input:   InputData{Equals: map[string]any{"value": "stored"}},
				},
				{
					ID: uuid.UUID{15: 7}, Service: "svc", Method: "M", Priority: 7,
					Inputs: []InputData{{Equals: map[string]any{"value": "stored"}}},
				},
			},
		},
		{
			name:  "snake case alias",
			query: query,
			stubs: []*Stub{newStub(1, 1, InputData{Equals: map[string]any{"user_name": "stored"}})},
		},
		{
			name: "session visibility",
			query: Query{
				Service: query.Service, Method: query.Method, Session: "tenant",
				Input: query.Input,
			},
			stubs: []*Stub{
				newStub(1, 1, InputData{Equals: map[string]any{"value": "global"}}),
				{
					ID: uuid.UUID{15: 2}, Service: "svc", Method: "M", Session: "tenant",
					Priority: 10, Input: InputData{Equals: map[string]any{"value": "tenant"}},
				},
				{
					ID: uuid.UUID{15: 3}, Service: "svc", Method: "M", Session: "foreign",
					Priority: 100, Input: InputData{Equals: map[string]any{"value": "foreign"}},
				},
			},
		},
		{
			name: "session query without a session-specific match",
			query: Query{
				Service: query.Service, Method: query.Method, Session: "other",
				Input: query.Input,
			},
			stubs: []*Stub{
				newStub(1, 1, InputData{Equals: map[string]any{"value": "global"}}),
				{
					ID: uuid.UUID{15: 2}, Service: "svc", Method: "M", Session: "foreign",
					Priority: 100, Input: InputData{Equals: map[string]any{"value": "foreign"}},
				},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			s := newSearcher()
			s.upsert(test.stubs...)

			for _, stub := range test.exhaust {
				s.stubCallCount[callCountKey{id: stub.ID, session: test.query.Session}] = 1
			}

			eligible := similarEligibleStubs(t, s, test.query)
			for _, stub := range eligible {
				require.False(t, s.fastMatchV2(test.query, stub), "oracle query must miss exact match")
			}

			require.Same(t, exhaustiveSimilarCandidate(s, test.query, eligible).stub, s.bestSimilarStub(test.query))

			if test.want != nil {
				require.Equal(t, test.want.ID, s.bestSimilarStub(test.query).ID)
			}
		})
	}

	t.Run("mutation lifecycle", func(t *testing.T) {
		t.Parallel()

		s := newSearcher()
		stubs := []*Stub{
			newStub(1, 1, InputData{Equals: map[string]any{"a": "stored"}}),
			{
				ID: uuid.UUID{15: 2}, Service: query.Service, Method: query.Method,
				Session: "tenant", Priority: 2,
				Input: InputData{Equals: map[string]any{"a": "session"}},
			},
			{
				ID: uuid.UUID{15: 3}, Service: query.Service, Method: query.Method,
				Session: "delete", Priority: 3,
				Input: InputData{Equals: map[string]any{"a": "delete"}},
			},
		}
		s.upsert(stubs...)
		assertSimilarOracle(t, s, query)

		updated := *stubs[0]
		updated.Priority = 10
		updated.Input = InputData{Equals: map[string]any{"b": "updated"}}
		s.upsert(&updated)
		assertSimilarOracle(t, s, query)

		s.del(stubs[1].ID)
		assertSimilarOracle(t, s, query)

		s.delBySession("delete")
		assertSimilarOracle(t, s, query)
	})
}

func TestSimilarSnapshotConcurrentMutations(t *testing.T) {
	t.Parallel()

	s := newSearcher()
	query := Query{
		Service: "svc", Method: "M", Session: "tenant",
		Input: []map[string]any{{"a": "request", "b": "request"}},
	}
	s.upsert(&Stub{
		ID: uuid.UUID{15: 1}, Service: query.Service, Method: query.Method,
		Input: InputData{Equals: map[string]any{"a": "stored"}},
	})

	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			for range 200 {
				s.bestSimilarStub(query)
			}
		})
	}

	for writer := range 2 {
		workers.Go(func() {
			id := uuid.New()
			for iteration := range 200 {
				stub := &Stub{
					ID: id, Service: query.Service, Method: query.Method,
					Priority: iteration,
					Input:    InputData{Equals: map[string]any{"a": "mutated"}},
				}
				if writer == 1 {
					stub.Session = query.Session
				}

				s.upsert(stub)

				if iteration%2 == 0 {
					s.del(id)
				}
			}
		})
	}

	workers.Wait()

	assertSimilarOracle(t, s, query)
}

func assertSimilarOracle(t *testing.T, s *searcher, query Query) {
	t.Helper()

	eligible := similarEligibleStubs(t, s, query)
	for _, stub := range eligible {
		require.False(t, s.fastMatchV2(query, stub), "oracle query must miss exact match")
	}

	require.Same(t, exhaustiveSimilarCandidate(s, query, eligible).stub, s.bestSimilarStub(query))
}

func similarEligibleStubs(t *testing.T, s *searcher, query Query) []*Stub {
	t.Helper()

	available, err := s.storage.findAllAvailable(query.Service, query.Method, query.Session)
	require.NoError(t, err)

	var eligible []*Stub

	for stub := range available {
		if s.isVisibleAndNotExhausted(stub, query.Session) {
			eligible = append(eligible, stub)
		}
	}

	return eligible
}

//nolint:cyclop,funlen,gocognit // The seeded generator deliberately varies matcher shapes and query inputs.
func TestSimilarSignatureDeterminesStructure(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(31, 7)) //nolint:gosec // A fixed seed makes property cases reproducible.
	keys := []string{"a", "b", "c"}

	newFields := func() map[string]any {
		fields := make(map[string]any)

		for _, key := range keys {
			if rng.IntN(2) == 0 {
				fields[key] = "value"
			}
		}

		return fields
	}

	newInput := func() InputData {
		input := InputData{}

		if rng.IntN(2) == 0 {
			input.Equals = newFields()
		}

		if rng.IntN(2) == 0 {
			input.Contains = newFields()
		}

		if rng.IntN(2) == 0 {
			input.Matches = newFields()
		}

		if rng.IntN(2) == 0 {
			input.Glob = newFields()
		}

		if rng.IntN(3) == 0 {
			input.AnyOf = []AnyOfElement{{Equals: newFields()}, {Contains: newFields()}}
		}

		return input
	}

	changeValues := func(input InputData) InputData {
		changed := InputData{
			Equals:   changeFieldValues(input.Equals),
			Contains: changeFieldValues(input.Contains),
			Matches:  changeFieldValues(input.Matches),
			Glob:     changeFieldValues(input.Glob),
		}

		for _, alt := range input.AnyOf {
			changed.AnyOf = append(changed.AnyOf, AnyOfElement{
				Equals:   changeFieldValues(alt.Equals),
				Contains: changeFieldValues(alt.Contains),
				Matches:  changeFieldValues(alt.Matches),
				Glob:     changeFieldValues(alt.Glob),
			})
		}

		return changed
	}

	for range 200 {
		first := &Stub{Input: newInput()}
		second := &Stub{Input: changeValues(first.Input)}

		if rng.IntN(2) == 0 {
			first.Headers.Equals = newFields()
			second.Headers.Equals = changeFieldValues(first.Headers.Equals)
		}

		if rng.IntN(3) == 0 {
			first.Inputs = []InputData{first.Input, newInput()}
			second.Inputs = []InputData{changeValues(first.Inputs[0]), changeValues(first.Inputs[1])}
		}

		require.True(t, sameSimilarSignature(first, second))
		require.Equal(t, similarSignatureHash(first), similarSignatureHash(second))
		require.Equal(t, countStubFields(first), countStubFields(second))

		for range 5 {
			query := Query{Input: []map[string]any{{}}}

			for _, key := range keys {
				if rng.IntN(2) == 0 {
					query.Input[0][key] = "query"
				}
			}

			if rng.IntN(2) == 0 {
				query.Input = append(query.Input, map[string]any{"a": "query"})
			}

			s := newSearcher()
			require.Equal(t, s.calcSpecificity(first, query), s.calcSpecificity(second, query))
		}
	}

	base := &Stub{Input: InputData{Equals: map[string]any{"a": "first", "b": "first"}}}
	equivalent := &Stub{Input: InputData{Equals: map[string]any{"b": "second", "a": "second"}}}
	require.True(t, sameSimilarSignature(base, equivalent))
	require.Equal(t, similarSignatureHash(base), similarSignatureHash(equivalent))

	differentKey := &Stub{Input: InputData{Equals: map[string]any{"a": "value", "c": "value"}}}
	differentFamily := &Stub{Input: InputData{Contains: map[string]any{"a": "value", "b": "value"}}}
	differentMatcherCount := &Stub{Inputs: []InputData{base.Input, {Equals: map[string]any{"a": "value"}}}}
	differentStreamShape := &Stub{Inputs: []InputData{base.Input}}
	differentHeaderCount := &Stub{Input: base.Input, Headers: InputHeader{Equals: map[string]any{"x": "value"}}}

	for _, different := range []*Stub{differentKey, differentFamily, differentMatcherCount, differentStreamShape, differentHeaderCount} {
		require.False(t, sameSimilarSignature(base, different))
	}
}

func TestSimilarSnapshotGroupsBySignature(t *testing.T) {
	t.Parallel()

	bucket := make([]*Stub, 0, 2012)
	appendStubs := func(count int, input InputData, headers InputHeader, stream bool) {
		for range count {
			stub := &Stub{
				ID:      uuid.New(),
				Service: "svc", Method: "M", Priority: len(bucket), Input: input, Headers: headers,
			}
			if stream {
				stub.Inputs = []InputData{input}
			}

			bucket = append(bucket, stub)
		}
	}

	appendStubs(1000, InputData{Equals: map[string]any{"a": "value"}}, InputHeader{}, false)
	appendStubs(1000, InputData{Equals: map[string]any{"a": "value", "b": "value"}}, InputHeader{}, false)
	appendStubs(10, InputData{Contains: map[string]any{"a": "value"}}, InputHeader{}, false)
	appendStubs(1, InputData{Matches: map[string]any{"a": "value"}}, InputHeader{}, true)
	appendStubs(1, InputData{Equals: map[string]any{"a": "value"}}, InputHeader{Equals: map[string]any{"header": "value"}}, false)
	slices.SortFunc(bucket, compareStubsByPriorityAndID)

	snapshot := buildSimilarSnapshot(bucket)
	require.Len(t, snapshot.groups, 5)

	var total int

	var simpleGroups int

	for _, group := range snapshot.groups {
		total += len(group.stubs)
		require.NotEmpty(t, group.stubs)
		require.True(t, slices.IsSortedFunc(group.stubs, compareStubsByPriorityAndID))

		if group.simple {
			simpleGroups++

			require.False(t, group.rep.DeclaresStreamMatchers())
			require.Zero(t, group.rep.Headers.Len())
			require.NotEmpty(t, group.rep.Input.Equals)
		}
	}

	require.Equal(t, len(bucket), total)
	require.Equal(t, 2, simpleGroups)
}

func changeFieldValues(fields map[string]any) map[string]any {
	if fields == nil {
		return nil
	}

	changed := make(map[string]any, len(fields))
	for key := range fields {
		changed[key] = "changed"
	}

	return changed
}
