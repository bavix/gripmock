package stuber_test

import (
	"fmt"
	"testing"

	"github.com/bavix/gripmock/v3/internal/infra/stuber"
)

func BenchmarkRegexLargeStubSearch(b *testing.B) {
	const count = 10_000

	stubs := make([]*stuber.Stub, count)
	for i := range count {
		stubs[i] = &stuber.Stub{
			Service: "bench.Service",
			Method:  "Call",
			Input: stuber.InputData{Matches: map[string]any{
				"id": fmt.Sprintf(`user-%05d`, i),
			}},
		}
	}

	searcher := stuber.NewBudgerigar()
	searcher.PutMany(stubs...)

	for _, tc := range []struct {
		name  string
		id    string
		found bool
	}{
		{name: "hit_last", id: "user-09999", found: true},
		{name: "miss_all", id: "user-xxxxx"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			query := stuber.Query{
				Service: "bench.Service",
				Method:  "Call",
				Input:   []map[string]any{{"id": tc.id}},
			}

			result, err := searcher.FindByQuery(query)
			if err != nil {
				b.Fatal(err)
			}

			if (result.Found() != nil) != tc.found {
				b.Fatalf("fixture found=%t, want %t", result.Found() != nil, tc.found)
			}

			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				_, _ = searcher.FindByQuery(query)
			}
		})
	}
}
