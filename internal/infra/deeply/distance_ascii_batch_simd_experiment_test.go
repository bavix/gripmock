//go:build goexperiment.simd && go1.27

package deeply //nolint:testpackage // exercises the internal ranker

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"simd"
)

func TestDistanceASCIIBatchSIMDMatchesScalar(t *testing.T) {
	t.Parallel()

	const patternLength = 128

	candidateCount := simd.BroadcastInt16s(0).Len()*2 + 1
	patterns := make([]string, candidateCount)
	subject := strings.Repeat("a", patternLength)

	for i := range patterns {
		chars := []byte(subject)
		chars[i] = 'b'
		chars[(i*7+13)%patternLength] = 'c'
		patterns[i] = string(chars)
	}

	transposed := transposeASCIIPatterns(patterns)
	got := make([]int16, len(patterns))
	distanceASCIIBatchSIMD(transposed, subject, got)

	for i, pattern := range patterns {
		want := int16(float64(patternLength) * (1 - distanceASCII(pattern, subject)))
		require.Equal(t, want, got[i], "candidate %d", i)
	}
}

func transposeASCIIPatterns(patterns []string) []int16 {
	patternLength := len(patterns[0])
	laneCount := simd.BroadcastInt16s(0).Len()
	stride := (len(patterns) + laneCount - 1) / laneCount * laneCount
	transposed := make([]int16, patternLength*stride)

	for position := range patternLength {
		for candidate, pattern := range patterns {
			transposed[position*stride+candidate] = int16(pattern[position])
		}
	}

	return transposed
}

func distanceASCIIBatchSIMD(transposed []int16, subject string, output []int16) {
	patternLength := len(subject)
	zero := simd.BroadcastInt16s(0)
	one := simd.BroadcastInt16s(1)
	laneCount := zero.Len()
	candidateCount := len(output)
	stride := len(transposed) / patternLength
	dp := make([]simd.Int16s, patternLength+1)
	// Go 1.27 SIMD vectors top out at 512 bits, so Int16s has at most 32 lanes.
	var laneDistances [32]int16

	for start := 0; start < candidateCount; start += laneCount {
		for position := range patternLength + 1 {
			dp[position] = simd.BroadcastInt16s(int16(position))
		}

		for row := 1; row <= len(subject); row++ {
			diagonal := dp[0]
			dp[0] = simd.BroadcastInt16s(int16(row))
			left := dp[0]
			actual := simd.BroadcastInt16s(int16(subject[row-1]))

			for column := 1; column <= patternLength; column++ {
				up := dp[column]
				pattern := simd.LoadInt16s(transposed[(column-1)*stride+start : (column-1)*stride+start+laneCount])
				cost := pattern.NotEqual(actual).ToInt16s().And(one)
				current := up.Add(one).Min(left.Add(one)).Min(diagonal.Add(cost))
				dp[column] = current
				diagonal = up
				left = current
			}
		}

		dp[patternLength].Store(laneDistances[:laneCount])
		copy(output[start:min(start+laneCount, candidateCount)], laneDistances[:min(laneCount, candidateCount-start)])
	}
}
