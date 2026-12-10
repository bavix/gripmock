package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScalingChartsIncludeNativeMemoryRSS(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.Mkdir("results-1", 0o755))
	require.NoError(t, os.Mkdir("charts", 0o755))

	for _, tc := range []struct {
		engine  string
		memory  float64
		through int
	}{
		{engine: "bavix", memory: 110.6, through: 1100},
		{engine: "native", memory: 777.7, through: 2200},
		{engine: "tkpd", memory: 220.6, through: 3300},
	} {
		writeChartFixture(t, filepath.Join("results-1", tc.engine+"-meta.json"), map[string]any{
			"image":     map[string]string{"bavix": "bavix/gripmock:3.25.1", "native": "native", "tkpd": "tkpd/gripmock:v1.14"}[tc.engine],
			"memory_mb": 1,
		})
		writeChartFixture(t, filepath.Join("results-1", tc.engine+"-equals-throughput.json"), []map[string]any{
			{"concurrency": 1, "rps": tc.through},
		})
		writeChartFixture(t, filepath.Join("results-1", tc.engine+"-equals-usage.json"), map[string]any{
			"mem_avg_mb": tc.memory,
		})
	}

	renderScalingCharts([]int{1}, "charts")

	memory, err := os.ReadFile(filepath.Join("charts", "memory-usage.svg"))
	require.NoError(t, err)
	for _, want := range []string{"Bavix v3.25.1 (Docker)", "Bavix v3.25.1 (native)", "Tokopedia v1.14.0 (Docker)", "111 MiB", "778 MiB", "221 MiB", "process RSS"} {
		require.Contains(t, string(memory), want)
	}
	require.NotContains(t, string(memory), ">1 MiB</text>")

	throughput, err := os.ReadFile(filepath.Join("charts", "throughput-equals.svg"))
	require.NoError(t, err)
	require.Contains(t, string(throughput), "Bavix v3.25.1 (native)")
}

func TestImageSizeChartUsesCompactDockerOnlyLabels(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.Mkdir("results-size", 0o755))
	require.NoError(t, os.Mkdir("charts", 0o755))

	for engine, image := range map[string]string{
		"bavix":  "gripmock-bench-go1.27.4:3.24.0",
		"native": "native",
		"tkpd":   "tkpd/gripmock:v1.14",
	} {
		writeChartFixture(t, filepath.Join("results-size", engine+"-meta.json"), map[string]any{
			"image": image,
			"size_mb": map[string]float64{"amd64": map[string]float64{
				"bavix":  50.66,
				"native": 73.37,
				"tkpd":   721.48,
			}[engine]},
		})
	}

	renderImageSizeChart(1, "charts")

	chart, err := os.ReadFile(filepath.Join("charts", "image-size.svg"))
	require.NoError(t, err)
	for _, want := range []string{"GripMock v3.24.0", "Tokopedia v1.14.0 (Docker)", "50.66 MiB", "721.48 MiB"} {
		require.Contains(t, string(chart), want)
	}
	require.NotContains(t, string(chart), "native")
	require.NotContains(t, string(chart), "73.37 MiB")
}

func TestAxisKeepsSmallValuesProportional(t *testing.T) {
	scale := newAxis([]series{{values: []float64{1, 0.001}}})

	require.InDelta(t, 0.001/1.2, scale.fraction(0.001), 1e-12)
}

func TestMatcherChartUsesOnlyMeasuredGlobValues(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.Mkdir("results-500", 0o755))
	require.NoError(t, os.Mkdir("charts", 0o755))

	for _, engine := range engines {
		writeChartFixture(t, filepath.Join("results-500", engine+"-equals-throughput.json"), []map[string]any{{"rps": 100}})
		writeChartFixture(t, filepath.Join("results-500", engine+"-contains-throughput.json"), []map[string]any{{"rps": 200}})
		writeChartFixture(t, filepath.Join("results-500", engine+"-matches-throughput.json"), []map[string]any{{"rps": 300}})
	}
	writeChartFixture(t, filepath.Join("results-500", "bavix-glob-throughput.json"), []map[string]any{{"rps": 400}})

	renderMatcherChart(500, "charts")

	chart, err := os.ReadFile(filepath.Join("charts", "matcher-kinds.svg"))
	require.NoError(t, err)
	for _, want := range []string{"equals", "contains", "matches", "glob", ">400</text>", ">N/A</text>"} {
		require.Contains(t, string(chart), want)
	}
	require.Equal(t, 2, strings.Count(string(chart), ">N/A</text>"))
	require.Equal(t, 3, strings.Count(string(chart), ">300</text>"))
}

func TestNoMatchChartDoesNotAssumeEveryStubIsExamined(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.Mkdir("results-1", 0o755))
	require.NoError(t, os.Mkdir("charts", 0o755))
	for _, engine := range engines {
		writeChartFixture(t, filepath.Join("results-1", engine+"-miss-throughput.json"), []map[string]any{{"rps": 100}})
	}

	renderScenarioChart([]int{1}, "charts", "miss", "miss.svg", "No match", "Peak requests/sec for requests that match no stub")

	chart, err := os.ReadFile(filepath.Join("charts", "miss.svg"))
	require.NoError(t, err)
	require.Contains(t, string(chart), "requests that match no stub")
	require.NotContains(t, string(chart), "every stub is examined")
}

func writeChartFixture(t *testing.T, path string, value any) {
	t.Helper()

	data, err := json.Marshal(value)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
}
