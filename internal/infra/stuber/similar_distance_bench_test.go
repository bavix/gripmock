package stuber_test

import (
	"strings"
	"testing"

	"github.com/bavix/gripmock/v3/internal/infra/stuber"
)

func BenchmarkSimilarSearchLongRegexMismatch(b *testing.B) {
	const (
		stubCount = 1000
		valueSize = 128
	)

	expected := strings.Repeat("a", valueSize-1) + "?"
	actual := strings.Repeat("b", valueSize)
	stubs := make([]*stuber.Stub, stubCount)

	for i := range stubCount {
		stubs[i] = &stuber.Stub{
			Service: "bench.Service",
			Method:  "Call",
			Input:   stuber.InputData{Matches: map[string]any{"value": expected}},
		}
	}

	searcher := stuber.NewBudgerigar()
	searcher.PutMany(stubs...)

	query := stuber.Query{
		Service: "bench.Service",
		Method:  "Call",
		Input:   []map[string]any{{"value": actual}},
	}

	result, err := searcher.FindByQuery(query)
	if err != nil {
		b.Fatal(err)
	}

	if result.Found() != nil || result.Similar() == nil {
		b.Fatal("fixture did not exercise the Similar result path")
	}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		_, _ = searcher.FindByQuery(query)
	}
}
