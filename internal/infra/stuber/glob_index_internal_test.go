package stuber

import (
	"fmt"
	"path"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func BenchmarkMatcherKinds(b *testing.B) {
	actual := map[string]any{"name": "user-000000"}
	glob := map[string]any{"name": "user-00000[0]"}
	regex := map[string]any{"name": "^user-00000[0]$"}

	b.Run("glob", func(b *testing.B) {
		for b.Loop() {
			if !globMatch(glob, actual) {
				b.Fatal("glob did not match")
			}
		}
	})
	b.Run("matches", func(b *testing.B) {
		for b.Loop() {
			if !matches(regex, actual) {
				b.Fatal("regex did not match")
			}
		}
	})
}

func BenchmarkMatcherLookup500(b *testing.B) {
	queries := []struct {
		name  string
		value string
		hit   bool
	}{
		{name: "hit", value: "user-000000", hit: true},
		{name: "miss", value: "not-present"},
	}

	for _, kind := range []string{"glob", "matches"} {
		b.Run(kind, func(b *testing.B) {
			stubs := make([]*Stub, 500)
			for i := range stubs {
				name := fmt.Sprintf("user-%06d", i)

				input := InputData{}
				if kind == "glob" {
					input.Glob = map[string]any{"name": name[:len(name)-1] + "[" + name[len(name)-1:] + "]"}
				} else {
					input.Matches = map[string]any{"name": "^" + name[:len(name)-1] + "[" + name[len(name)-1:] + "]$"}
				}

				stubs[i] = &Stub{Service: "svc", Method: "M", Input: input}
			}

			bgr := NewBudgerigar()
			bgr.PutMany(stubs...)

			for _, input := range queries {
				b.Run(input.name, func(b *testing.B) {
					query := Query{Service: "svc", Method: "M", Input: []map[string]any{{"name": input.value}}}

					b.ResetTimer()

					for b.Loop() {
						result, err := bgr.FindByQuery(query)
						if err != nil || (result.Found() != nil) != input.hit {
							b.Fatal("unexpected matching result")
						}
					}
				})
			}
		})
	}
}

func TestGlobIndexNarrowsSingleValuePatterns(t *testing.T) {
	t.Parallel()

	stubs := []*Stub{
		{ID: uuid.New(), Service: "svc", Method: "M", Input: InputData{Glob: map[string]any{"name": "user-00000[0]"}}},
		{ID: uuid.New(), Service: "svc", Method: "M", Input: InputData{Glob: map[string]any{"name": "user-00000[1]"}}},
		{ID: uuid.New(), Service: "svc", Method: "M", Input: InputData{Glob: map[string]any{"name": "other-*"}}},
	}

	b := NewBudgerigar()
	b.PutMany(stubs...)

	indexes, err := b.searcher.storage.posByPN("svc", "M")
	require.NoError(t, err)

	candidates, ok := b.searcher.storage.indexedCandidates(indexes, map[string]any{"name": "user-000000"})
	require.True(t, ok)
	require.ElementsMatch(t, []uuid.UUID{stubs[0].ID, stubs[2].ID}, stubIDs(candidates))

	result, err := b.FindByQuery(Query{Service: "svc", Method: "M", Input: []map[string]any{{"name": "user-000000"}}})
	require.NoError(t, err)
	require.Equal(t, stubs[0].ID, result.Found().ID)
}

func TestGlobLiteralExtractsOnlySingletonPatterns(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		pattern string
		want    string
		ok      bool
	}{
		{pattern: "user-00000[0]", want: "user-000000", ok: true},
		{pattern: `user-00000\?`, want: "user-00000?", ok: true},
		{pattern: "user-*", ok: false},
		{pattern: "user-00000[0-9]", ok: false},
		{pattern: "user-00000[!0]", ok: false},
		{pattern: "user-00000[", ok: false},
		{pattern: "�", ok: false},
		{pattern: string([]byte{0xff}), ok: false},
	} {
		got, ok := globLiteral(tc.pattern)
		require.Equal(t, tc.ok, ok, tc.pattern)
		require.Equal(t, tc.want, got, tc.pattern)
	}
}

func TestSimpleGlobFastPathMatchesPathMatch(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		pattern string
		value   string
		want    bool
		fast    bool
	}{
		{pattern: "hello", value: "hello", want: true, fast: true},
		{pattern: "hello", value: "world", fast: true},
		{pattern: "prefix[0]", value: "prefix0", want: true, fast: true},
		{pattern: "prefix[0]", value: "prefix1", fast: true},
		{pattern: "prefix[0]", value: "prefix/0", fast: true},
		{pattern: "prefix[é]", value: "prefixé"},
		{pattern: "�", value: string([]byte{0xff})},
		{pattern: "prefix*", value: "prefix/value"},
		{pattern: `prefix\[0]`, value: "prefix[0]"},
		{pattern: "prefix[", value: "prefix["},
	} {
		got, handled := simpleGlobMatch(tc.pattern, tc.value)
		require.Equal(t, tc.fast, handled, tc.pattern)

		if handled {
			want, err := path.Match(tc.pattern, tc.value)
			require.NoError(t, err)
			require.Equal(t, want, got, tc.pattern)
			require.Equal(t, tc.want, got, tc.pattern)
		}
	}
}

func FuzzSimpleGlobMatch(f *testing.F) {
	f.Add("literal", "literal")
	f.Add("prefix[0]", "prefix0")
	f.Add("prefix[0]", "prefix/0")
	f.Add("prefix*", "prefix/value")
	f.Add(`escaped\[`, "escaped[")
	f.Add("prefix[é]", "prefixé")

	f.Fuzz(func(t *testing.T, pattern, value string) {
		got, handled := simpleGlobMatch(pattern, value)
		if !handled {
			return
		}

		want, err := path.Match(pattern, value)
		require.NoError(t, err)
		require.Equal(t, want, got)
	})
}
