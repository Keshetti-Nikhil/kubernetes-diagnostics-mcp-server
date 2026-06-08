// Package viz renders benchmark charts with go-chart. Palette "Pager Red".
package viz

import (
	"io"
	"os"
	"path/filepath"

	chart "github.com/wcharczuk/go-chart/v2"
	"github.com/wcharczuk/go-chart/v2/drawing"

	"github.com/Keshetti-Nikhil/kubernetes-diagnostics-mcp-server/internal/bench"
)

var palette = []drawing.Color{
	drawing.ColorFromHex("D00000"), drawing.ColorFromHex("DC2F02"), drawing.ColorFromHex("E85D04"),
	drawing.ColorFromHex("F48C06"), drawing.ColorFromHex("FFBA08"), drawing.ColorFromHex("370617"),
}
var (
	bg   = drawing.ColorFromHex("FFF8F2")
	grid = drawing.ColorFromHex("F2DCC9")
)

func vals(rs []bench.MethodResult, pick func(bench.MethodResult) float64) []chart.Value {
	out := make([]chart.Value, len(rs))
	for i, r := range rs {
		out[i] = chart.Value{Value: pick(r), Label: r.Method, Style: chart.Style{FillColor: palette[i%len(palette)]}}
	}
	return out
}

func bar(title string, vs []chart.Value) chart.BarChart {
	return chart.BarChart{
		Title: title, Background: chart.Style{FillColor: bg}, Canvas: chart.Style{FillColor: bg},
		Height: 460, Width: 760, BarWidth: 90,
		YAxis: chart.YAxis{Style: chart.Style{StrokeColor: grid}}, Bars: vs,
	}
}

func save(c interface {
	Render(chart.RendererProvider, io.Writer) error
}, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return c.Render(chart.PNG, f)
}

// RenderAll writes the six benchmark charts to outDir.
func RenderAll(s bench.Summary, outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	rs := s.Results
	p := func(i int) string { return filepath.Join(outDir, "chart_"+string(rune('0'+i))+".png") }

	bars := []struct {
		path string
		c    chart.BarChart
	}{
		{p(1), bar("Detection precision", vals(rs, func(r bench.MethodResult) float64 { return r.Precision }))},
		{p(2), bar("Detection recall", vals(rs, func(r bench.MethodResult) float64 { return r.Recall }))},
		{p(3), bar("Detection F1", vals(rs, func(r bench.MethodResult) float64 { return r.F1 }))},
		{p(4), bar("Pods flagged", vals(rs, func(r bench.MethodResult) float64 { return float64(r.NFlagged) }))},
	}
	for _, b := range bars {
		if err := save(&b.c, b.path); err != nil {
			return err
		}
	}

	// 5. precision-recall scatter
	if err := save(scatter("Precision vs recall", rs,
		func(r bench.MethodResult) (float64, float64) { return r.Recall, r.Precision },
		"recall", "precision"), p(5)); err != nil {
		return err
	}
	// 6. F1 vs flagged volume
	return save(scatter("F1 vs pods flagged", rs,
		func(r bench.MethodResult) (float64, float64) { return float64(r.NFlagged), r.F1 },
		"pods flagged", "F1"), p(6))
}

func scatter(title string, rs []bench.MethodResult, xy func(bench.MethodResult) (float64, float64), xn, yn string) *chart.Chart {
	xs := make([]float64, len(rs))
	ys := make([]float64, len(rs))
	anns := make([]chart.Value2, len(rs))
	for i, r := range rs {
		x, y := xy(r)
		xs[i], ys[i] = x, y
		anns[i] = chart.Value2{XValue: x, YValue: y, Label: r.Method}
	}
	return &chart.Chart{
		Title: title, Background: chart.Style{FillColor: bg}, Canvas: chart.Style{FillColor: bg},
		Height: 460, Width: 760,
		XAxis: chart.XAxis{Name: xn}, YAxis: chart.YAxis{Name: yn},
		Series: []chart.Series{
			chart.ContinuousSeries{Style: chart.Style{StrokeWidth: 0, DotWidth: 7, DotColor: palette[0]}, XValues: xs, YValues: ys},
			chart.AnnotationSeries{Annotations: anns},
		},
	}
}
