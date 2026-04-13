package observability

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Metrics is a tiny Prometheus-compatible registry. We implement just the
// three metric types we actually need (Counter, Gauge, Histogram), expose
// them in the Prometheus text exposition format, and call it done. Pulling
// in the official client_golang would be ~30 transitive dependencies for
// what amounts to <300 lines.
//
// Concurrency model: each metric is keyed by name+sorted-label-values, all
// reads and writes go through atomics where possible, and the registry
// itself is guarded by an RWMutex only on first registration.
type Metrics struct {
	mu         sync.RWMutex
	counters   map[string]*Counter
	gauges     map[string]*Gauge
	histograms map[string]*Histogram
}

// NewMetrics returns an empty registry.
func NewMetrics() *Metrics {
	return &Metrics{
		counters:   map[string]*Counter{},
		gauges:     map[string]*Gauge{},
		histograms: map[string]*Histogram{},
	}
}

// Counter is a monotonically-increasing float metric.
type Counter struct {
	name, help string
	labels     []string
	series     sync.Map // labelKey -> *counterSeries
}

type counterSeries struct {
	labels []string
	val    uint64 // bits of float64
}

// NewCounter registers (or returns the existing) counter.
func (m *Metrics) NewCounter(name, help string, labelNames ...string) *Counter {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.counters[name]; ok {
		return c
	}
	c := &Counter{name: name, help: help, labels: labelNames}
	m.counters[name] = c
	return c
}

// Inc adds 1 to the counter for the given label values.
func (c *Counter) Inc(labelValues ...string) { c.Add(1, labelValues...) }

// Add increments by v.
func (c *Counter) Add(v float64, labelValues ...string) {
	key := joinLabels(labelValues)
	s, ok := c.series.Load(key)
	if !ok {
		s, _ = c.series.LoadOrStore(key, &counterSeries{labels: append([]string(nil), labelValues...)})
	}
	cs := s.(*counterSeries)
	for {
		old := atomic.LoadUint64(&cs.val)
		newV := float64FromBits(old) + v
		if atomic.CompareAndSwapUint64(&cs.val, old, float64ToBits(newV)) {
			return
		}
	}
}

// Gauge is a float metric that can go up or down.
type Gauge struct {
	name, help string
	labels     []string
	series     sync.Map
}

type gaugeSeries struct {
	labels []string
	val    uint64
}

func (m *Metrics) NewGauge(name, help string, labelNames ...string) *Gauge {
	m.mu.Lock()
	defer m.mu.Unlock()
	if g, ok := m.gauges[name]; ok {
		return g
	}
	g := &Gauge{name: name, help: help, labels: labelNames}
	m.gauges[name] = g
	return g
}

func (g *Gauge) Set(v float64, labelValues ...string) {
	key := joinLabels(labelValues)
	s, ok := g.series.Load(key)
	if !ok {
		s, _ = g.series.LoadOrStore(key, &gaugeSeries{labels: append([]string(nil), labelValues...)})
	}
	atomic.StoreUint64(&s.(*gaugeSeries).val, float64ToBits(v))
}

// Histogram is a fixed-bucket distribution. We pre-declare the buckets at
// registration time; runtime mutation isn't supported (and isn't needed).
type Histogram struct {
	name, help string
	labels     []string
	buckets    []float64
	series     sync.Map
}

type histogramSeries struct {
	mu      sync.Mutex
	labels  []string
	counts  []uint64
	sum     float64
	count   uint64
}

// DefaultBuckets are seconds-oriented and cover ~1ms to ~10s — sufficient
// for tagging HTTP request durations and outbound LLM call latencies.
var DefaultBuckets = []float64{
	0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
}

func (m *Metrics) NewHistogram(name, help string, buckets []float64, labelNames ...string) *Histogram {
	m.mu.Lock()
	defer m.mu.Unlock()
	if h, ok := m.histograms[name]; ok {
		return h
	}
	if buckets == nil {
		buckets = DefaultBuckets
	}
	h := &Histogram{name: name, help: help, labels: labelNames, buckets: buckets}
	m.histograms[name] = h
	return h
}

func (h *Histogram) Observe(v float64, labelValues ...string) {
	key := joinLabels(labelValues)
	s, ok := h.series.Load(key)
	if !ok {
		s, _ = h.series.LoadOrStore(key, &histogramSeries{
			labels: append([]string(nil), labelValues...),
			counts: make([]uint64, len(h.buckets)),
		})
	}
	hs := s.(*histogramSeries)
	hs.mu.Lock()
	for i, b := range h.buckets {
		if v <= b {
			hs.counts[i]++
		}
	}
	hs.sum += v
	hs.count++
	hs.mu.Unlock()
}

// Handler returns an http.Handler that emits all registered metrics in the
// Prometheus text exposition format.
func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		m.write(w)
	})
}

func (m *Metrics) write(w io.Writer) {
	m.mu.RLock()
	counters := make([]*Counter, 0, len(m.counters))
	for _, c := range m.counters {
		counters = append(counters, c)
	}
	gauges := make([]*Gauge, 0, len(m.gauges))
	for _, g := range m.gauges {
		gauges = append(gauges, g)
	}
	hists := make([]*Histogram, 0, len(m.histograms))
	for _, h := range m.histograms {
		hists = append(hists, h)
	}
	m.mu.RUnlock()
	sort.Slice(counters, func(i, j int) bool { return counters[i].name < counters[j].name })
	sort.Slice(gauges, func(i, j int) bool { return gauges[i].name < gauges[j].name })
	sort.Slice(hists, func(i, j int) bool { return hists[i].name < hists[j].name })

	for _, c := range counters {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n", c.name, c.help, c.name)
		c.series.Range(func(_, v any) bool {
			cs := v.(*counterSeries)
			fmt.Fprintf(w, "%s%s %g\n", c.name, formatLabels(c.labels, cs.labels), float64FromBits(atomic.LoadUint64(&cs.val)))
			return true
		})
	}
	for _, g := range gauges {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n", g.name, g.help, g.name)
		g.series.Range(func(_, v any) bool {
			gs := v.(*gaugeSeries)
			fmt.Fprintf(w, "%s%s %g\n", g.name, formatLabels(g.labels, gs.labels), float64FromBits(atomic.LoadUint64(&gs.val)))
			return true
		})
	}
	for _, h := range hists {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s histogram\n", h.name, h.help, h.name)
		h.series.Range(func(_, v any) bool {
			hs := v.(*histogramSeries)
			hs.mu.Lock()
			defer hs.mu.Unlock()
			for i, b := range h.buckets {
				ls := formatLabelsWithExtra(h.labels, hs.labels, "le", fmt.Sprintf("%g", b))
				fmt.Fprintf(w, "%s_bucket%s %d\n", h.name, ls, hs.counts[i])
			}
			ls := formatLabelsWithExtra(h.labels, hs.labels, "le", "+Inf")
			fmt.Fprintf(w, "%s_bucket%s %d\n", h.name, ls, hs.count)
			fmt.Fprintf(w, "%s_sum%s %g\n", h.name, formatLabels(h.labels, hs.labels), hs.sum)
			fmt.Fprintf(w, "%s_count%s %d\n", h.name, formatLabels(h.labels, hs.labels), hs.count)
			return true
		})
	}
}

// joinLabels turns []string{"a","b"} into "a\x00b" — cheap, allocation-free
// map key. We never expose this string anywhere.
func joinLabels(vs []string) string { return strings.Join(vs, "\x00") }

func formatLabels(names, values []string) string {
	if len(names) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteByte('{')
	for i, n := range names {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(n)
		sb.WriteString(`="`)
		if i < len(values) {
			sb.WriteString(escapeLabel(values[i]))
		}
		sb.WriteByte('"')
	}
	sb.WriteByte('}')
	return sb.String()
}

func formatLabelsWithExtra(names, values []string, extraName, extraVal string) string {
	if len(names) == 0 {
		return `{` + extraName + `="` + escapeLabel(extraVal) + `"}`
	}
	var sb strings.Builder
	sb.WriteByte('{')
	for i, n := range names {
		sb.WriteString(n)
		sb.WriteString(`="`)
		if i < len(values) {
			sb.WriteString(escapeLabel(values[i]))
		}
		sb.WriteString(`",`)
	}
	sb.WriteString(extraName)
	sb.WriteString(`="`)
	sb.WriteString(escapeLabel(extraVal))
	sb.WriteString(`"}`)
	return sb.String()
}

func escapeLabel(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	return v
}

// Float-bit helpers — we store float64 in atomic uint64s so the metric
// values can be updated lock-free with CAS.
func float64ToBits(v float64) uint64    { return math.Float64bits(v) }
func float64FromBits(u uint64) float64 { return math.Float64frombits(u) }