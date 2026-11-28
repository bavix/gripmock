package deeply

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDistanceCapsOversizedComparisons(t *testing.T) {
	t.Parallel()

	huge := strings.Repeat("a", 1<<20)
	other := strings.Repeat("b", 1<<20)

	start := time.Now()
	score := distance(huge, other)
	elapsed := time.Since(start)

	require.InDelta(t, 0.0, score, 1e-9, "oversized comparisons score as not similar")
	require.Less(t, elapsed, time.Second, "oversized comparison must not run the quadratic algorithm")
}

func TestRankMatchStaysFastOnLargePayloads(t *testing.T) {
	t.Parallel()

	expected := map[string]any{"field": strings.Repeat("x", 512)}
	actual := map[string]any{"field": strings.Repeat("y", 1<<20)}

	start := time.Now()

	for range 100 {
		RankMatch(expected, actual)
	}

	require.Less(t, time.Since(start), 2*time.Second, "ranking large payloads must stay cheap")
}

func TestDistanceStillScoresNormalStrings(t *testing.T) {
	t.Parallel()

	require.InDelta(t, 1.0, distance("gripmock", "gripmock"), 1e-9)
	require.Greater(t, distance("gripmock", "gripmocc"), 0.5)
	require.Greater(t, distance("gripmock", "gripmocc"), distance("gripmock", "totally-different"))
}

func TestDistanceExactlyAtCap(t *testing.T) {
	t.Parallel()

	side := 1
	for side*side <= maxDistanceCells {
		side *= 2
	}

	side /= 2

	within := distance(strings.Repeat("a", side), strings.Repeat("a", side-1)+"b")
	require.Greater(t, within, 0.0, "a comparison at the cap is still scored")
}

func TestDistanceASCIIMatchesReference(t *testing.T) {
	t.Parallel()

	values := []string{""}

	for length := 1; length <= 6; length++ {
		for bits := range 1 << length {
			value := make([]byte, length)
			for i := range value {
				value[i] = 'a' + byte(bits>>i&1)
			}

			values = append(values, string(value))
		}
	}

	for _, left := range values {
		for _, right := range values {
			require.InDelta(t, referenceDistanceASCII(left, right), distance(left, right), 1e-12)
		}
	}

	for _, pair := range [][2]string{
		{strings.Repeat("a", 64), strings.Repeat("a", 63) + "b"},
		{strings.Repeat("a", 64), strings.Repeat("b", 129)},
		{strings.Repeat("a", 65), strings.Repeat("b", 65)},
		{"prefix" + strings.Repeat("a", 70) + "suffix", "prefix" + strings.Repeat("b", 70) + "suffix"},
	} {
		require.InDelta(t, referenceDistanceASCII(pair[0], pair[1]), distance(pair[0], pair[1]), 1e-12)
	}
}

func referenceDistanceASCII(s, t string) float64 {
	column := make([]int, len(s)+1)
	for i := range column {
		column[i] = i
	}

	for x := 1; x <= len(t); x++ {
		column[0] = x
		diagonal := x - 1

		for y := 1; y <= len(s); y++ {
			oldDiagonal := column[y]

			cost := 0
			if s[y-1] != t[x-1] {
				cost = 1
			}

			column[y] = min(column[y]+1, column[y-1]+1, diagonal+cost)
			diagonal = oldDiagonal
		}
	}

	longest := max(len(s), len(t))
	if longest == 0 {
		return 1
	}

	return float64(longest-column[len(s)]) / float64(longest)
}
