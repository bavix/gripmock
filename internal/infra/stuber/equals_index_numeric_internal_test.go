package stuber

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestEqualsIndexFindsMatchesStubForNumericQuery(t *testing.T) {
	t.Parallel()

	for name, queryValue := range map[string]any{
		"json.Number": json.Number("123"),
		"int":         123,
		"int64":       int64(123),
		"float64":     float64(123),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			budgerigar := NewBudgerigar()
			budgerigar.PutMany(&Stub{
				ID:      uuid.New(),
				Service: "svc",
				Method:  "M",
				Input:   InputData{Matches: map[string]any{"id": "^123$"}},
				Output:  Output{Data: map[string]any{"ok": true}},
			})

			result, err := budgerigar.FindByQuery(Query{
				Service: "svc",
				Method:  "M",
				Input:   []map[string]any{{"id": queryValue}},
			})

			require.NoError(t, err)
			require.NotNil(t, result)
			require.NotNil(t, result.Found(), "matches stub must be found for a numeric query field")
		})
	}
}

func TestEqualsIndexStillRejectsNonMatchingNumeric(t *testing.T) {
	t.Parallel()

	budgerigar := NewBudgerigar()
	budgerigar.PutMany(&Stub{
		ID:      uuid.New(),
		Service: "svc",
		Method:  "M",
		Input:   InputData{Matches: map[string]any{"id": "^123$"}},
		Output:  Output{Data: map[string]any{"ok": true}},
	})

	result, err := budgerigar.FindByQuery(Query{
		Service: "svc",
		Method:  "M",
		Input:   []map[string]any{{"id": json.Number("456")}},
	})

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Nil(t, result.Found())
}

func TestEqualsIndexStringStubUnaffected(t *testing.T) {
	t.Parallel()

	budgerigar := NewBudgerigar()
	budgerigar.PutMany(&Stub{
		ID:      uuid.New(),
		Service: "svc",
		Method:  "M",
		Input:   InputData{Equals: map[string]any{"name": "gripmock"}},
		Output:  Output{Data: map[string]any{"ok": true}},
	})

	found, err := budgerigar.FindByQuery(Query{
		Service: "svc",
		Method:  "M",
		Input:   []map[string]any{{"name": "gripmock"}},
	})
	require.NoError(t, err)
	require.NotNil(t, found.Found())

	missing, err := budgerigar.FindByQuery(Query{
		Service: "svc",
		Method:  "M",
		Input:   []map[string]any{{"name": "other"}},
	})
	require.NoError(t, err)
	require.Nil(t, missing.Found())
}

func TestEqualsIndexUsesScalarAnchorForNestedEquals(t *testing.T) {
	t.Parallel()

	highPriority := mixedEqualsStub("alice", "mobile", 5)
	lowPriority := mixedEqualsStub("alice", "mobile", 1)
	nestedMismatch := mixedEqualsStub("alice", "web", 0)
	scalarMismatch := mixedEqualsStub("bob", "mobile", 0)
	query := mixedEqualsQuery("alice", "mobile")

	budgerigar := NewBudgerigar()

	budgerigar.PutMany(highPriority, lowPriority, nestedMismatch, scalarMismatch)

	indexes, err := budgerigar.searcher.storage.posByPN(query.Service, query.Method)
	require.NoError(t, err)

	candidates, ok := budgerigar.searcher.storage.indexedCandidates(indexes, query.Input[0])
	require.True(t, ok)
	require.ElementsMatch(t, []uuid.UUID{highPriority.ID, lowPriority.ID, nestedMismatch.ID}, stubIDs(candidates))

	allStubs, err := budgerigar.searcher.storage.findAll(query.Service, query.Method)
	require.NoError(t, err)
	exhaustive, err := budgerigar.searcher.processStubs(query, collectStubs(allStubs))
	require.NoError(t, err)

	optimized, err := budgerigar.FindByQuery(query)
	require.NoError(t, err)
	require.NotNil(t, optimized.Found())
	require.NotNil(t, exhaustive.Found())
	require.Equal(t, exhaustive.Found().ID, optimized.Found().ID)
	require.Equal(t, highPriority.ID, optimized.Found().ID)
}

func TestEqualsIndexSelectsNarrowestPostingWithinMatcherShape(t *testing.T) {
	t.Parallel()

	const count = 3_000

	const userCount = count / 4

	stubs := make([]*Stub, count)
	for i := range count {
		stubs[i] = &Stub{
			ID:      uuid.New(),
			Service: "EcommerceService",
			Method:  "CreateOrder",
			Input: InputData{Equals: map[string]any{
				"user_id":        fmt.Sprintf("user-%06d", i%userCount),
				"payment_method": []string{"card", "wallet", "bank_transfer"}[i%3],
				"items":          []any{map[string]any{"product_id": fmt.Sprintf("product-%06d", i), "quantity": 2}},
			}},
		}
	}

	budgerigar := NewBudgerigar()
	budgerigar.PutMany(stubs...)

	query := Query{
		Service: "EcommerceService",
		Method:  "CreateOrder",
		Input: []map[string]any{{
			"user_id":        "user-000000",
			"payment_method": "card",
			"items":          []any{map[string]any{"product_id": "product-000000", "quantity": 2}},
		}},
	}

	indexes, err := budgerigar.searcher.storage.posByPN(query.Service, query.Method)
	require.NoError(t, err)

	candidates, ok := budgerigar.searcher.storage.indexedCandidates(indexes, query.Input[0])
	require.True(t, ok)
	require.Len(t, candidates, 4, "all matching candidates must share the most selective required scalar field")
	require.Contains(t, stubIDs(candidates), stubs[0].ID)

	allStubs, err := budgerigar.searcher.storage.findAll(query.Service, query.Method)
	require.NoError(t, err)
	exhaustive, err := budgerigar.searcher.processStubs(query, collectStubs(allStubs))
	require.NoError(t, err)

	optimized, err := budgerigar.FindByQuery(query)
	require.NoError(t, err)
	require.NotNil(t, exhaustive.Found())
	require.NotNil(t, optimized.Found())
	require.Equal(t, exhaustive.Found().ID, optimized.Found().ID)
	require.Equal(t, stubs[0].ID, optimized.Found().ID)
}

func TestEqualsIndexSkipsShapesWithImpossibleRequiredFields(t *testing.T) {
	t.Parallel()

	const count = 1_000

	stubs := make([]*Stub, 0, count+2)
	for range count {
		stubs = append(stubs, &Stub{
			ID: uuid.New(), Service: "svc", Method: "M",
			Input: InputData{Equals: map[string]any{"value": "known", "tenant": "fixed"}},
		})
	}

	sameShape := &Stub{
		ID: uuid.New(), Service: "svc", Method: "M",
		Input: InputData{Equals: map[string]any{"value": "known"}},
	}
	unindexed := &Stub{
		ID: uuid.New(), Service: "svc", Method: "M",
		Input: InputData{Equals: map[string]any{"profile": map[string]any{"tier": "gold"}}},
	}
	stubs = append(stubs, sameShape, unindexed)

	budgerigar := NewBudgerigar()
	budgerigar.PutMany(stubs...)

	for _, input := range []map[string]any{
		{"value": "known"},
		{"value": "known", "tenant": "absent"},
	} {
		query := Query{Service: "svc", Method: "M", Input: []map[string]any{input}}
		indexes, err := budgerigar.searcher.storage.posByPN(query.Service, query.Method)
		require.NoError(t, err)

		candidates, ok := budgerigar.searcher.storage.indexedCandidates(indexes, query.Input[0])
		require.True(t, ok)
		require.ElementsMatch(t, []uuid.UUID{sameShape.ID, unindexed.ID}, stubIDs(candidates))
		require.ElementsMatch(t, []uuid.UUID{sameShape.ID}, matchingStubIDs(budgerigar.searcher, query, stubs))
	}
}

func TestEqualsIndexPreservesAliasesAndExtraQueryFieldsAcrossShapes(t *testing.T) {
	t.Parallel()

	camelAlias := &Stub{
		ID:       uuid.New(),
		Service:  "svc",
		Method:   "M",
		Priority: 2,
		Input:    InputData{Equals: map[string]any{"userName": "alice", "city": "berlin"}},
	}
	snakeAliasMismatch := &Stub{
		ID:      uuid.New(),
		Service: "svc",
		Method:  "M",
		Input:   InputData{Equals: map[string]any{"user_name": "alice", "city": "berlin"}},
	}
	extraQueryFields := &Stub{
		ID:       uuid.New(),
		Service:  "svc",
		Method:   "M",
		Priority: 10,
		Input:    InputData{Equals: map[string]any{"payment_method": "card"}},
	}
	stubs := []*Stub{camelAlias, snakeAliasMismatch, extraQueryFields}
	budgerigar := NewBudgerigar()
	budgerigar.PutMany(stubs...)

	query := Query{
		Service: "svc",
		Method:  "M",
		Input: []map[string]any{{
			"user_name":      "wrong",
			"userName":       "alice",
			"city":           "berlin",
			"payment_method": "card",
		}},
	}

	indexes, err := budgerigar.searcher.storage.posByPN(query.Service, query.Method)
	require.NoError(t, err)

	candidates, ok := budgerigar.searcher.storage.indexedCandidates(indexes, query.Input[0])
	require.True(t, ok)

	require.Subset(
		t,
		stubIDs(candidates),
		matchingStubIDs(budgerigar.searcher, query, stubs),
		"indexed candidates must contain every exhaustive match",
	)
	require.Contains(t, stubIDs(candidates), camelAlias.ID)
	require.Contains(t, stubIDs(candidates), extraQueryFields.ID)

	exhaustive, err := budgerigar.searcher.processStubs(query, stubs)
	require.NoError(t, err)
	optimized, err := budgerigar.FindByQuery(query)
	require.NoError(t, err)
	require.NotNil(t, exhaustive.Found())
	require.NotNil(t, optimized.Found())
	require.Equal(t, exhaustive.Found().ID, optimized.Found().ID)
}

func TestEqualsIndexIncludesUnindexedShapeCandidates(t *testing.T) {
	t.Parallel()

	indexed := &Stub{
		ID:      uuid.New(),
		Service: "svc",
		Method:  "M",
		Input:   InputData{Equals: map[string]any{"name": "alice"}},
	}
	unindexed := &Stub{
		ID:      uuid.New(),
		Service: "svc",
		Method:  "M",
		Input:   InputData{Equals: map[string]any{"profile": map[string]any{"tier": "gold"}}},
	}
	stubs := []*Stub{indexed, unindexed}
	budgerigar := NewBudgerigar()
	budgerigar.PutMany(stubs...)

	query := Query{Service: "svc", Method: "M", Input: []map[string]any{{
		"name":    "alice",
		"profile": map[string]any{"tier": "gold"},
	}}}

	indexes, err := budgerigar.searcher.storage.posByPN(query.Service, query.Method)
	require.NoError(t, err)

	candidates, ok := budgerigar.searcher.storage.indexedCandidates(indexes, query.Input[0])
	require.True(t, ok)
	require.Contains(t, stubIDs(candidates), unindexed.ID)
	require.Subset(t, stubIDs(candidates), matchingStubIDs(budgerigar.searcher, query, stubs))
}

func TestFindIndexShapeChecksKeysWithinHashBucket(t *testing.T) {
	t.Parallel()

	first := &equalsIndexShape{keys: []string{"city", "userName"}}
	second := &equalsIndexShape{keys: []string{"city", "user_name"}}
	shapes := []*equalsIndexShape{first, second}

	require.Same(t, first, findIndexShape(shapes, map[string]any{"city": "berlin", "userName": "alice"}))
	require.Same(t, second, findIndexShape(shapes, map[string]any{"city": "berlin", "user_name": "alice"}))
	require.Nil(t, findIndexShape(shapes, map[string]any{"city": "berlin", "country": "de"}))
}

func TestEqualsIndexAnchorTracksUpdateAndDelete(t *testing.T) {
	t.Parallel()

	budgerigar := NewBudgerigar()
	stub := mixedEqualsStub("alice", "mobile", 0)
	budgerigar.PutMany(stub)

	updated := mixedEqualsStub("carol", "mobile", 0)
	updated.ID = stub.ID
	budgerigar.PutMany(updated)

	updatedQuery := mixedEqualsQuery("carol", "mobile")
	updatedResult, err := budgerigar.FindByQuery(updatedQuery)
	require.NoError(t, err)
	require.NotNil(t, updatedResult.Found())
	require.Equal(t, stub.ID, updatedResult.Found().ID)

	oldQuery, err := budgerigar.FindByQuery(mixedEqualsQuery("alice", "mobile"))
	require.NoError(t, err)
	require.Nil(t, oldQuery.Found())

	budgerigar.DeleteByID(stub.ID)
	deletedResult, err := budgerigar.FindByQuery(updatedQuery)
	require.ErrorIs(t, err, ErrStubNotFound)
	require.Nil(t, deletedResult)
}

func mixedEqualsStub(user, source string, priority int) *Stub {
	return &Stub{
		ID:       uuid.New(),
		Service:  "svc",
		Method:   "M",
		Priority: priority,
		Input: InputData{Equals: map[string]any{
			"user_name": user,
			"attempt":   json.Number("7"),
			"metadata":  map[string]any{"source": source},
		}},
	}
}

func mixedEqualsQuery(user, source string) Query {
	return Query{
		Service: "svc",
		Method:  "M",
		Input: []map[string]any{{
			"userName": user,
			"attempt":  json.Number("7"),
			"metadata": map[string]any{"source": source},
		}},
	}
}

func stubIDs(stubs []*Stub) []uuid.UUID {
	ids := make([]uuid.UUID, len(stubs))
	for i, stub := range stubs {
		ids[i] = stub.ID
	}

	return ids
}

func matchingStubIDs(searcher *searcher, query Query, stubs []*Stub) []uuid.UUID {
	var ids []uuid.UUID

	for _, stub := range stubs {
		if searcher.fastMatchV2(query, stub) {
			ids = append(ids, stub.ID)
		}
	}

	return ids
}
