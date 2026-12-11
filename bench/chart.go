package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var engines = [3]string{"bavix", "native", "tkpd"}

const (
	canvasW = 1100
	canvasH = 560

	plotLeft   = 115.0
	plotRight  = 1060.0
	plotTop    = 110.0
	plotBottom = 470.0
	plotWidth  = plotRight - plotLeft
	plotHeight = plotBottom - plotTop

	barWidth = 56.0
	barGap   = 12.0

	fontFamily = "-apple-system,BlinkMacSystemFont,Segoe UI,Helvetica,Arial,sans-serif"
)

func runChart() {
	outDir := "../docs/public/bench"
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		log.Fatalf("mkdir %s: %v", outDir, err)
	}

	counts := sweepDirs()
	if len(counts) == 0 {
		log.Fatalf("no results-<count> directories found; run the bench first")
	}

	renderScalingCharts(counts, outDir)
	renderScenarioChart(counts, outDir, "miss", "throughput-miss.svg",
		"Throughput vs Stub Count -- No Match",
		"Peak requests/sec for requests that match no stub")
	renderScenarioChart(counts, outDir, "mixed", "throughput-mixed.svg",
		"Throughput vs Stub Count -- Mixed Unary Workload",
		"Peak requests/sec across GetProduct and CreateOrder calls")
	renderMatcherChart(counts[0], outDir)
	renderCPUChart(counts, outDir)
	renderStartupChart(counts[0], outDir)
	renderLatencyChart(counts[0], outDir)
	renderImageSizeChart(counts[len(counts)-1], outDir)

	log.Printf("wrote charts to %s", outDir)
}

func renderScalingCharts(counts []int, outDir string) {
	labels := make([]string, len(counts))
	metrics := map[string][3][]float64{}

	for _, key := range []string{"rps", "memory"} {
		metrics[key] = [3][]float64{make([]float64, len(counts)), make([]float64, len(counts)), make([]float64, len(counts))}
	}

	for i, count := range counts {
		dir := fmt.Sprintf("results-%d", count)
		labels[i] = humanCount(count)

		for k, engine := range engines {
			metrics["rps"][k][i] = peakRPS(filepath.Join(dir, engine+"-equals-throughput.json"))
			u := readJSON[usage](filepath.Join(dir, engine+"-equals-usage.json"))
			metrics["memory"][k][i] = u.MemAvgMB
		}
	}

	write(filepath.Join(outDir, "throughput-equals.svg"), renderChart(
		"Throughput vs Stub Count",
		"Peak requests/sec across the concurrency sweep. Higher is better",
		labels, newSeries(metrics["rps"][0], metrics["rps"][1], metrics["rps"][2]),
		func(v float64) string { return fmt.Sprintf("%.0f", v) },
	))

	write(filepath.Join(outDir, "memory-usage.svg"), renderChart(
		"Average Memory Under Load",
		"Equals at concurrency 100; Docker stats for containers, process RSS for native",
		labels, newSeries(metrics["memory"][0], metrics["memory"][1], metrics["memory"][2]),
		func(v float64) string { return fmt.Sprintf("%.0f MiB", v) },
	))

}

func renderScenarioChart(counts []int, outDir, scenario, file, title, subtitle string) {
	labels := make([]string, len(counts))
	vals := [3][]float64{make([]float64, len(counts)), make([]float64, len(counts)), make([]float64, len(counts))}

	for i, count := range counts {
		dir := fmt.Sprintf("results-%d", count)
		labels[i] = humanCount(count)

		for k, engine := range engines {
			vals[k][i] = peakRPS(filepath.Join(dir, engine+"-"+scenario+"-throughput.json"))
		}
	}

	write(filepath.Join(outDir, file), renderChart(
		title, subtitle,
		labels, newSeries(vals[0], vals[1], vals[2]),
		func(v float64) string { return fmt.Sprintf("%.0f", v) },
	))
}

// renderCPUChart draws throughput per core. Raw consumption is not comparable
// on its own -- an engine serving far more requests is expected to consume
// more -- so the work done is divided out.
func renderCPUChart(counts []int, outDir string) {
	labels := make([]string, len(counts))
	perCore := [3][]float64{}

	for k := range engines {
		perCore[k] = make([]float64, len(counts))
	}

	for i, count := range counts {
		dir := fmt.Sprintf("results-%d", count)
		labels[i] = humanCount(count)

		for k, engine := range engines {
			u, ok := readJSONOpt[usage](filepath.Join(dir, engine+"-equals-usage.json"))
			if !ok {
				log.Printf("skipping the CPU chart: no usage samples for %s at %s stubs", engine, humanCount(count))

				return
			}

			if cores := u.CPUAvg / 100; cores > 0 {
				perCore[k][i] = peakRPS(filepath.Join(dir, engine+"-equals-throughput.json")) / cores
			}
		}
	}

	write(filepath.Join(outDir, "efficiency-cpu.svg"), renderChart(
		"CPU Efficiency",
		"Requests per second delivered per CPU core consumed. Higher is better",
		labels, newSeries(perCore[0], perCore[1], perCore[2]),
		func(v float64) string { return fmt.Sprintf("%.0f", v) },
	))
}

func renderMatcherChart(count int, outDir string) {
	dir := fmt.Sprintf("results-%d", count)
	scenarios := []string{"equals", "contains", "matches", "glob"}

	var vals [3][]float64
	var missing [3][]bool

	for k, engine := range engines {
		vals[k] = make([]float64, len(scenarios))
		missing[k] = make([]bool, len(scenarios))
		for i, scenario := range scenarios {
			path := filepath.Join(dir, engine+"-"+scenario+"-throughput.json")
			if scenario == "glob" {
				points, ok := readJSONOpt[[]throughputPoint](path)
				if !ok {
					missing[k][i] = true
					continue
				}
				for _, point := range points {
					vals[k][i] = max(vals[k][i], point.RPS)
				}
				continue
			}
			vals[k][i] = peakRPS(path)
		}
	}

	all := newSeries(vals[0], vals[1], vals[2])
	for k := range all {
		all[k].missing = missing[k]
	}

	write(filepath.Join(outDir, "matcher-kinds.svg"), renderChart(
		"Matcher Kinds",
		fmt.Sprintf("Peak requests/sec at %s stubs by matcher type. Higher is better; missing measurements are N/A", humanCount(count)),
		scenarios,
		all,
		func(v float64) string { return fmt.Sprintf("%.0f", v) },
	))
}

func renderLatencyChart(count int, outDir string) {
	dir := fmt.Sprintf("results-%d", count)
	labels := []string{"avg", "p50", "p95", "p99"}

	var vals [3][]float64

	for k, engine := range engines {
		r := readJSON[benchReport](filepath.Join(dir, engine+"-equals.json"))
		vals[k] = []float64{
			float64(r.Summary.AverageNs) / 1e6,
			r.latencyMs(50), r.latencyMs(95), r.latencyMs(99),
		}
	}

	write(filepath.Join(outDir, "latency-percentiles.svg"), renderChart(
		"Latency Distribution",
		fmt.Sprintf("At %s stubs, merged across the concurrency sweep. Lower is better",
			humanCount(count)),
		labels, newSeries(vals[0], vals[1], vals[2]),
		func(v float64) string { return fmt.Sprintf("%.2f ms", v) },
	))
}

func renderStartupChart(count int, outDir string) {
	dir := fmt.Sprintf("results-%d", count)
	var vals [3][]float64

	var runs int

	for k, engine := range engines {
		m := readJSON[meta](filepath.Join(dir, engine+"-meta.json"))
		vals[k] = []float64{m.Startup.Min, m.Startup.Avg, m.Startup.Max}
		runs = m.Startup.Runs
	}

	write(filepath.Join(outDir, "startup-ready.svg"), renderChart(
		"Startup Time",
		fmt.Sprintf("Until the service answers gRPC reflection, one stub loaded, over %d runs", runs),
		[]string{"min", "avg", "max"},
		newSeries(vals[0], vals[1], vals[2]),
		func(v float64) string { return fmt.Sprintf("%.2f s", v) },
	))
}

func renderImageSizeChart(count int, outDir string) {
	dir := "results-size"
	if _, err := os.Stat(filepath.Join(dir, "bavix-meta.json")); err != nil {
		dir = fmt.Sprintf("results-%d", count)
	}

	bavixMeta := readJSON[meta](filepath.Join(dir, "bavix-meta.json"))
	tkpdMeta := readJSON[meta](filepath.Join(dir, "tkpd-meta.json"))

	if !comparableSizes(bavixMeta.SizeMB, tkpdMeta.SizeMB) {
		log.Printf("skipping image-size.svg: missing local amd64 artifact size")

		return
	}

	write(filepath.Join(outDir, "image-size.svg"), renderChart(
		"Docker Image Size (Unpacked)",
		"Local linux/amd64 image sizes",
		[]string{"linux/amd64"},
		[]series{
			{id: "bavix", label: dockerImageLabel(bavixMeta.Image), from: "#2FBF8F", to: "#2FBF8F", value: "#F4F7FB", legend: "#B6C2D2",
				values: []float64{bavixMeta.SizeMB["amd64"]}},
			{id: "tkpd", label: "Tokopedia " + imageVersion(tkpdMeta.Image) + " (Docker)", from: "#F4B24E", to: "#F4B24E", value: "#F4F7FB", legend: "#B6C2D2",
				values: []float64{tkpdMeta.SizeMB["amd64"]}},
		},
		func(v float64) string { return fmt.Sprintf("%.2f MiB", v) },
	))
}

func comparableSizes(a, b map[string]float64) bool {
	for _, sizes := range []map[string]float64{a, b} {
		if sizes["amd64"] == 0 {
			return false
		}
	}

	return true
}

func dockerImageLabel(image string) string {
	if version := imageVersion(image); version != "" {
		return "GripMock " + version
	}

	return "GripMock"
}

// readJSONOpt returns the zero value when the file is absent, for artefacts a
// results directory may predate.
func readJSONOpt[T any](path string) (T, bool) {
	var v T

	data, err := os.ReadFile(path)
	if err != nil {
		return v, false
	}

	if err := json.Unmarshal(data, &v); err != nil {
		log.Fatalf("parse %s: %v", path, err)
	}

	return v, true
}

func readJSON[T any](path string) T {
	var v T
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(data, &v); err != nil {
		log.Fatalf("parse %s: %v", path, err)
	}
	return v
}

func write(path, content string) {
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		log.Fatalf("write %s: %v", path, err)
	}
}

type series struct {
	id      string
	label   string
	from    string
	to      string
	value   string
	legend  string
	values  []float64
	missing []bool
}

// axis maps a value to a fraction of the plot height. It is deliberately
// linear: a bar reads as length from zero, so proportions on the page match
// proportions in the data. A log axis would make a value a thousand times
// smaller look merely a third shorter.
type axis struct {
	max float64
}

func newAxis(all []series) axis {
	maxVal := 0.0

	for _, s := range all {
		for i, v := range s.values {
			if i < len(s.missing) && s.missing[i] {
				continue
			}
			maxVal = max(maxVal, v)
		}
	}

	if maxVal <= 0 {
		return axis{max: 1}
	}

	return axis{max: maxVal * 1.2}
}

// fraction returns where value sits on the axis, in [0, 1].
func (a axis) fraction(value float64) float64 {
	if value <= 0 {
		return 0
	}

	return value / a.max
}

// ticks returns the gridline values from the top of the axis down.
func (a axis) ticks() []float64 {
	const steps = 5

	values := make([]float64, 0, steps+1)
	for i := range steps + 1 {
		values = append(values, a.max*float64(steps-i)/steps)
	}

	return values
}

func renderChart(title, subtitle string, categories []string, all []series, format func(float64) string) string {
	scale := newAxis(all)

	var b strings.Builder

	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-labelledby="chart-title chart-description">`+"\n", canvasW, canvasH, canvasW, canvasH)
	fmt.Fprintf(&b, `<title id="chart-title">%s</title>`+"\n", escape(title))
	fmt.Fprintf(&b, `<desc id="chart-description">%s. %s. Linear scale from zero. Categories: %s.</desc>`+"\n", escape(title), escape(subtitle), escape(strings.Join(categories, ", ")))
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%d" height="%d" fill="#0B1220"/>`+"\n", canvasW, canvasH)
	fmt.Fprintf(&b, `<text x="90" y="48" fill="#F4F7FB" font-size="32" font-family="%s" font-weight="700">%s</text>`+"\n", fontFamily, escape(title))
	fmt.Fprintf(&b, `<text x="90" y="78" fill="#B6C2D2" font-size="17" font-family="%s">%s</text>`+"\n", fontFamily, escape(subtitle))

	gridlines := scale.ticks()

	for i, value := range gridlines {
		y := plotTop + float64(i)*(plotHeight/float64(len(gridlines)-1))

		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#2B394C" stroke-width="1"/>`+"\n", plotLeft, y, plotRight, y)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="end" fill="#B6C2D2" font-size="15" font-family="%s">%s</text>`+"\n",
			plotLeft-10, y+5, fontFamily, format(value))
	}

	drawBars(&b, scale, categories, all, format)

	for k, s := range all {
		x := 90 + float64(k)*220

		fmt.Fprintf(&b, `<rect x="%.0f" y="524" width="14" height="14" fill="%s" rx="3"/>`+"\n", x, s.from)
		fmt.Fprintf(&b, `<text x="%.0f" y="537" fill="%s" font-size="14" font-family="%s">%s</text>`+"\n", x+22, s.legend, fontFamily, escape(s.label))
	}

	b.WriteString("</svg>\n")

	return b.String()
}

func newSeries(bavix, native, tkpd []float64) []series {
	versions := [2]string{imageVersion(os.Getenv("BAVIX_IMAGE")), imageVersion(os.Getenv("TKPD_IMAGE"))}
	if dirs := sweepDirs(); len(dirs) > 0 {
		dir := fmt.Sprintf("results-%d", dirs[0])
		if m, ok := readJSONOpt[meta](filepath.Join(dir, "bavix-meta.json")); ok && m.Image != "" {
			versions[0] = imageVersion(m.Image)
		}
		if m, ok := readJSONOpt[meta](filepath.Join(dir, "tkpd-meta.json")); ok && m.Image != "" {
			versions[1] = imageVersion(m.Image)
		}
	}
	bavixVersion, tkpdVersion := "", ""
	if versions[0] != "" {
		bavixVersion = " " + versions[0]
	}
	if versions[1] != "" {
		tkpdVersion = " " + versions[1]
	}

	return []series{
		{id: "bavix", label: "Bavix" + bavixVersion + " (Docker)", from: "#2FBF8F", to: "#2FBF8F", value: "#F4F7FB", legend: "#B6C2D2", values: bavix},
		{id: "native", label: "Bavix" + bavixVersion + " (native)", from: "#6FA8FF", to: "#6FA8FF", value: "#F4F7FB", legend: "#B6C2D2", values: native},
		{id: "tkpd", label: "Tokopedia" + tkpdVersion + " (Docker)", from: "#F4B24E", to: "#F4B24E", value: "#F4F7FB", legend: "#B6C2D2", values: tkpd},
	}
}

func imageVersion(image string) string {
	if i := strings.LastIndex(image, ":"); i >= 0 {
		version := strings.TrimPrefix(image[i+1:], "v")
		if strings.Count(version, ".") == 1 {
			version += ".0"
		}

		return "v" + version
	}

	return ""
}

// drawBars encodes each value as length from the axis floor. That reading only
// holds on a linear axis, where the floor is zero.
func drawBars(b *strings.Builder, scale axis, categories []string, all []series, format func(float64) string) {
	slot := plotWidth / float64(len(categories))
	count := float64(len(all))
	width := min(barWidth, (slot-barGap*(count+1))/count)
	group := width*count + barGap*(count-1)
	margin := (slot - group) / 2

	for i, cat := range categories {
		slotStart := plotLeft + float64(i)*slot + margin

		for k, s := range all {
			x := slotStart + float64(k)*(width+barGap)
			if i < len(s.missing) && s.missing[i] {
				fmt.Fprintf(b, `<text x="%.1f" y="%.1f" text-anchor="middle" fill="%s" font-size="15" font-family="%s">N/A</text>`+"\n", x+width/2, plotBottom-8, s.value, fontFamily)
				continue
			}
			h := scale.fraction(s.values[i]) * plotHeight
			y := plotBottom - h

			fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" rx="3"/>`+"\n", x, y, width, h, s.from)
			fmt.Fprintf(b, `<text x="%.1f" y="%.1f" text-anchor="middle" fill="%s" font-size="15" font-family="%s">%s</text>`+"\n", x+width/2, y-8, s.value, fontFamily, format(s.values[i]))
		}

		fmt.Fprintf(b, `<text x="%.1f" y="510" text-anchor="middle" fill="#F4F7FB" font-size="15" font-family="%s">%s</text>`+"\n", slotStart+group/2, fontFamily, escape(cat))
	}
}

func escape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "gen" {
		if len(os.Args) != 5 {
			log.Fatalf("usage: %s gen <count> <stubs.json> <names.csv>", os.Args[0])
		}

		var count int
		if _, err := fmt.Sscanf(os.Args[2], "%d", &count); err != nil || count < 1 {
			log.Fatalf("invalid stub count %q", os.Args[2])
		}

		if err := generateDataset(count, os.Args[3], os.Args[4]); err != nil {
			log.Fatalf("generate dataset: %v", err)
		}

		return
	}

	if len(os.Args) > 1 && os.Args[1] == "mixed" {
		if len(os.Args) != 5 {
			log.Fatalf("usage: %s mixed <count> <stubs.json> <tests-dir>", os.Args[0])
		}

		var count int
		if _, err := fmt.Sscanf(os.Args[2], "%d", &count); err != nil || count < 1 {
			log.Fatalf("invalid stub count %q", os.Args[2])
		}

		if err := generateMixedDataset(count, os.Args[3], os.Args[4]); err != nil {
			log.Fatalf("generate mixed dataset: %v", err)
		}

		return
	}

	runChart()
}

func sweepDirs() []int {
	entries, err := filepath.Glob("results-*")
	if err != nil {
		return nil
	}

	var counts []int

	for _, entry := range entries {
		var n int
		if _, err := fmt.Sscanf(entry, "results-%d", &n); err != nil {
			continue
		}

		if _, err := os.Stat(filepath.Join(entry, "bavix-equals-throughput.json")); err != nil {
			continue
		}

		counts = append(counts, n)
	}

	sort.Ints(counts)

	return counts
}

func peakRPS(path string) float64 {
	var best float64

	for _, point := range readJSON[[]throughputPoint](path) {
		best = max(best, point.RPS)
	}

	return best
}

func humanCount(n int) string {
	switch {
	case n >= 1_000_000 && n%1_000_000 == 0:
		return fmt.Sprintf("%dM", n/1_000_000)
	case n >= 1000 && n%1000 == 0:
		return fmt.Sprintf("%dk", n/1000)
	default:
		return fmt.Sprint(n)
	}
}
