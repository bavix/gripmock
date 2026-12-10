package stuber

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestEqualsIndexPreservesMixedFieldTypes(t *testing.T) {
	t.Parallel()

	for name, value := range map[string]any{
		"int":         7,
		"json_number": json.Number("7"),
		"bool":        true,
		"null":        nil,
		"object":      map[string]any{"nested": 7},
		"array":       []any{7},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			matching := &Stub{ID: uuid.New(), Service: "svc", Method: "Call", Input: InputData{
				Equals: map[string]any{"x": "fixed", "y": value},
			}}
			stringStub := &Stub{ID: uuid.New(), Service: "svc", Method: "Call", Input: InputData{
				Equals: map[string]any{"x": "other", "y": "7"},
			}}
			decoy := &Stub{ID: uuid.New(), Service: "svc", Method: "Call", Input: InputData{
				Equals: map[string]any{"x": "fixed", "y": 8},
			}}
			query := Query{Service: "svc", Method: "Call", Input: []map[string]any{{"x": "fixed", "y": value}}}
			budgerigar := NewBudgerigar()
			budgerigar.PutMany(matching, stringStub, decoy)

			indexes, err := budgerigar.searcher.storage.posByPN(query.Service, query.Method)
			require.NoError(t, err)

			candidates, ok := budgerigar.searcher.storage.indexedCandidates(indexes, query.Input[0])
			require.True(t, ok)
			require.Contains(t, stubIDs(candidates), matching.ID)

			result, err := budgerigar.FindByQuery(query)
			require.NoError(t, err)
			require.NotNil(t, result.Found())
			require.Equal(t, matching.ID, result.Found().ID)

			updated := *matching
			updated.Input.Equals = map[string]any{"x": "fixed", "y": "changed"}
			budgerigar.PutMany(&updated)
			result, err = budgerigar.FindByQuery(query)
			require.NoError(t, err)
			require.Nil(t, result.Found())

			query.Input = []map[string]any{{"x": "fixed", "y": "changed"}}
			result, err = budgerigar.FindByQuery(query)
			require.NoError(t, err)
			require.NotNil(t, result.Found())
			require.Equal(t, matching.ID, result.Found().ID)

			budgerigar.PutMany(matching)
			budgerigar.DeleteByID(matching.ID)

			query.Input = []map[string]any{{"x": "fixed", "y": value}}
			result, err = budgerigar.FindByQuery(query)
			require.NoError(t, err)
			require.Nil(t, result.Found())
		})
	}
}
