package metrics

import (
	"net/http"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Namespace for all redigo metrics.
const Namespace = "redigo"

// Metrics collects Prometheus metrics for the redigo server.
type Metrics struct {
	connections    prometheus.Gauge
	commandsTotal  *prometheus.CounterVec
	commandErrors  *prometheus.CounterVec
	commandLatency *prometheus.HistogramVec
	keyspaceSize   prometheus.Gauge
	keysExpired    prometheus.Counter
	keysEvicted    prometheus.Counter

	registry *prometheus.Registry
	handler  http.Handler
	mu       sync.Mutex
}

// New creates a Metrics instance with its own private registry. Each call
// produces an independent set of collectors, so it is safe to call New
// multiple times (e.g. in tests).
func New() *Metrics {
	r := prometheus.NewRegistry()

	m := &Metrics{
		connections: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: Namespace,
			Name:      "connections",
			Help:      "Number of active client connections.",
		}),
		commandsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: Namespace,
			Name:      "commands_total",
			Help:      "Total number of commands executed, by command name and result.",
		}, []string{"command", "result"}),
		commandErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: Namespace,
			Name:      "command_errors_total",
			Help:      "Total number of command errors, by command name and error type.",
		}, []string{"command", "error"}),
		commandLatency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: Namespace,
			Name:      "command_duration_seconds",
			Help:      "Histogram of command execution latency, by command name.",
			Buckets:   prometheus.ExponentialBuckets(0.0001, 2, 20),
		}, []string{"command"}),
		keyspaceSize: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: Namespace,
			Name:      "keyspace_keys",
			Help:      "Number of keys in the keyspace.",
		}),
		keysExpired: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: Namespace,
			Name:      "keys_expired_total",
			Help:      "Total number of keys expired.",
		}),
		keysEvicted: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: Namespace,
			Name:      "keys_evicted_total",
			Help:      "Total number of keys evicted.",
		}),
		registry: r,
	}

	r.MustRegister(
		m.connections,
		m.commandsTotal,
		m.commandErrors,
		m.commandLatency,
		m.keyspaceSize,
		m.keysExpired,
		m.keysEvicted,
	)

	m.handler = promhttp.HandlerFor(r, promhttp.HandlerOpts{})

	return m
}

// Handler returns an HTTP handler exposing the /metrics endpoint.
func (m *Metrics) Handler() http.Handler {
	return m.handler
}

// ServeHTTP implements http.Handler so *Metrics can be used directly with
// http.ListenAndServe or mux.Handle.
func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.handler.ServeHTTP(w, r)
}

// IncrConnections increments the active connection count.
func (m *Metrics) IncrConnections() {
	m.connections.Inc()
}

// DecrConnections decrements the active connection count.
func (m *Metrics) DecrConnections() {
	m.connections.Dec()
}

// ObserveCommand records a command execution.
func (m *Metrics) ObserveCommand(cmd string, result string, latency float64) {
	m.commandsTotal.WithLabelValues(cmd, result).Inc()
	m.commandLatency.WithLabelValues(cmd).Observe(latency)
}

// ObserveCommandError records a command error.
func (m *Metrics) ObserveCommandError(cmd string, errType string) {
	m.commandErrors.WithLabelValues(cmd, errType).Inc()
}

// SetKeyspaceSize sets the current number of keys.
func (m *Metrics) SetKeyspaceSize(n int) {
	m.keyspaceSize.Set(float64(n))
}

// IncrKeysExpired increments the expired keys counter.
func (m *Metrics) IncrKeysExpired() {
	m.keysExpired.Inc()
}

// IncrKeysEvicted increments the evicted keys counter.
func (m *Metrics) IncrKeysEvicted() {
	m.keysEvicted.Inc()
}

// Compile-time checks.
var _ http.Handler = (*Metrics)(nil)
