// Package metrics holds the Prometheus series every service exposes on GET /metrics.
// The scrape job (one per service) supplies the service label.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request latency by route template.",
		Buckets: []float64{.005, .01, .025, .05, .1, .2, .3, .5, 1, 2.5, 5},
	}, []string{"method", "route", "status"})

	Published = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "broker_messages_published_total",
		Help: "Messages published to RabbitMQ (result: ok | error).",
	}, []string{"routing_key", "result"})

	Consumed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "broker_messages_consumed_total",
		Help: "Messages handled per queue (result: ack | retry | dlq | dropped | requeued).",
	}, []string{"queue", "result"})

	HandlerDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "broker_handler_duration_seconds",
		Help:    "Consumer handler latency.",
		Buckets: prometheus.DefBuckets,
	}, []string{"queue"})
)
