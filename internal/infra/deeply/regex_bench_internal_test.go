package deeply

import (
	"fmt"
	"regexp"
	"testing"
)

//nolint:gochecknoglobals
var (
	regexBenchResult bool
	regexBenchIndex  []int
	regexBenchScore  float64
)

type regexBenchCase struct {
	name    string
	pattern string
	input   string
}

func BenchmarkRegexOperations(b *testing.B) {
	patterns := []regexBenchCase{
		{name: "short_match", pattern: `^user-[0-9]+$`, input: "user-123"},
		{name: "short_miss", pattern: `^user-[0-9]+$`, input: "admin-123"},
		{name: "long_match", pattern: `^/api/v[0-9]+/users/[a-z0-9_-]+(?:/profile)?$`, input: "/api/v2/users/alice_42/profile"},
		{name: "long_miss", pattern: `^/api/v[0-9]+/users/[a-z0-9_-]+(?:/profile)?$`, input: "/assets/images/avatar.png"},
		{name: "unicode", pattern: `^пользователь-[\p{L}]+$`, input: "пользователь-\u6771\u4eac"},
	}

	for _, tc := range patterns {
		b.Run(tc.name, func(b *testing.B) { benchmarkRegexPattern(b, tc) })
	}
}

func benchmarkRegexPattern(b *testing.B, tc regexBenchCase) {
	b.Helper()

	benchmarkRegexStdlib(b, tc)
	benchmarkRegexSelected(b, tc)
	benchmarkRegexPaths(b, tc)
}

func benchmarkRegexStdlib(b *testing.B, tc regexBenchCase) {
	b.Helper()

	b.Run("stdlib_match_string", func(b *testing.B) {
		re := regexp.MustCompile(tc.pattern)

		b.ReportAllocs()
		b.ResetTimer()

		for range b.N {
			regexBenchResult = re.MatchString(tc.input)
		}
	})

	b.Run("stdlib_find_string_index", func(b *testing.B) {
		re := regexp.MustCompile(tc.pattern)

		b.ReportAllocs()
		b.ResetTimer()

		for range b.N {
			regexBenchIndex = re.FindStringIndex(tc.input)
		}
	})
}

func benchmarkRegexSelected(b *testing.B, tc regexBenchCase) {
	b.Helper()

	b.Run("cache_warm_match", func(b *testing.B) {
		re, err := compileRegex(tc.pattern)
		if err != nil {
			b.Fatal(err)
		}

		b.ReportAllocs()
		b.ResetTimer()

		for range b.N {
			regexBenchResult = re.MatchString(tc.input)
		}
	})

	b.Run("cache_warm_find_string_index", func(b *testing.B) {
		re, err := compileRegex(tc.pattern)
		if err != nil {
			b.Fatal(err)
		}

		b.ReportAllocs()
		b.ResetTimer()

		for range b.N {
			regexBenchIndex = re.FindStringIndex(tc.input)
		}
	})
}

func benchmarkRegexPaths(b *testing.B, tc regexBenchCase) {
	b.Helper()

	b.Run("nested_matcher", func(b *testing.B) {
		expect := map[string]any{"payload": map[string]any{"value": tc.pattern}}
		actual := map[string]any{"payload": map[string]any{"value": tc.input}}

		b.ReportAllocs()
		b.ResetTimer()

		for range b.N {
			regexBenchResult = MatchesIgnoreArrayOrder(expect, actual)
		}
	})

	b.Run("similar_score", func(b *testing.B) {
		expect := map[string]any{"payload": map[string]any{"value": tc.pattern}}
		actual := map[string]any{"payload": map[string]any{"value": tc.input}}

		b.ReportAllocs()
		b.ResetTimer()

		for range b.N {
			regexBenchScore = RankMatch(expect, actual)
		}
	})
}

func BenchmarkRegexStdlibCompileCold(b *testing.B) {
	patterns := make([]string, 10000)
	for i := range patterns {
		patterns[i] = fmt.Sprintf(`^request-%d-[a-z]+$`, i)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := range b.N {
		_, err := regexp.Compile(patterns[i%len(patterns)])
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRegexStdlibCompileBeyondCache(b *testing.B) {
	patterns := make([]string, regexCacheSize+10000)
	for i := range patterns {
		patterns[i] = fmt.Sprintf(`^uncached-request-%d-[a-z]+$`, regexCacheSize+i)
	}

	for _, pattern := range patterns[:min(len(patterns), regexCacheSize)] {
		_, err := compileRegex(pattern)
		if err != nil {
			b.Fatal(err)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := range b.N {
		_, err := compileRegex(patterns[regexCacheSize+i%10000])
		if err != nil {
			b.Fatal(err)
		}
	}
}
