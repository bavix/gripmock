package stuber

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func BenchmarkSimilarRanking(b *testing.B) {
	for _, matcher := range []string{"equals", "contains", "nested", "regex"} {
		for _, layout := range []string{"homogeneous", "winner_first", "winner_last"} {
			b.Run(matcher+"/"+layout, func(b *testing.B) {
				query, stubs := similarBenchmarkFixture(matcher, layout)
				s := newSearcher()

				b.ReportAllocs()
				b.ResetTimer()

				for b.Loop() {
					_ = s.bestSimilarCandidate(query, stubs)
				}
			})
		}
	}
}

func BenchmarkSimilarMiss(b *testing.B) {
	for _, matcher := range []string{"equals", "contains", "nested", "regex"} {
		for _, layout := range []string{"homogeneous", "winner_first", "winner_last"} {
			b.Run(matcher+"/"+layout, func(b *testing.B) {
				query, stubs := similarBenchmarkFixture(matcher, layout)
				s := newSearcher()
				s.upsert(stubs...)
				result, err := s.find(query)
				require.NoError(b, err)
				require.Nil(b, result.Found())
				require.NotNil(b, result.Similar())
				b.ReportAllocs()
				b.ResetTimer()

				for b.Loop() {
					_, _ = s.find(query)
				}
			})
		}
	}
}

func BenchmarkSimilarHomogeneousComparison(b *testing.B) {
	for _, matcher := range []string{"equals", "contains", "nested", "regex"} {
		for _, engine := range []string{"legacy", "candidate"} {
			b.Run("matcher="+matcher+"/engine="+engine, func(b *testing.B) {
				query, stubs := similarBenchmarkFixture(matcher, "homogeneous")
				s := newSearcher()

				rank := func() similarCandidate { return legacySimilarCandidate(s, query, stubs) }
				if engine == "candidate" {
					rank = func() similarCandidate { return s.bestSimilarCandidate(query, stubs) }
				}

				b.ReportAllocs()
				b.ResetTimer()

				for b.Loop() {
					_ = rank()
				}
			})
		}
	}
}

func similarBenchmarkFixture(matcher, layout string) (Query, []*Stub) {
	query := Query{Service: "bench.Service", Method: "Call", Input: []map[string]any{{
		"value": strings.Repeat("b", 128), "extra": "actual",
	}}}
	stubs := make([]*Stub, 1000)

	for i := range stubs {
		fields := map[string]any{"value": "expected"}
		input := InputData{Equals: fields}

		switch matcher {
		case "contains":
			query.Input[0]["value"] = "actual"
			input = InputData{Contains: fields}
		case "nested":
			query.Input[0]["value"] = map[string]any{"region": "north", "kind": "vendor"}
			fields["value"] = map[string]any{"region": "south", "kind": "customer"}
			input = InputData{Contains: fields}
		case "regex":
			fields["value"] = strings.Repeat("a", 127) + "?"
			input = InputData{Matches: fields}
		}

		if (layout == "winner_first" && i == 0) || (layout == "winner_last" && i == len(stubs)-1) {
			fields["extra"] = "different"
		}

		stubs[i] = &Stub{
			ID:      uuid.UUID{13: 1, 14: byte(i >> 8), 15: byte(i)},
			Service: query.Service, Method: query.Method, Input: input,
		}
	}

	return query, stubs
}
