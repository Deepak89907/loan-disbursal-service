package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	DisbursementsCreated = promauto.NewCounter(prometheus.CounterOpts{
		Name: "disbursements_created_total",
		Help: "Total disbursement requests created",
	})

	DisbursementsProcessed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "disbursements_processed_total",
		Help: "Total disbursements processed by final status",
	}, []string{"status", "channel"})

	PaymentAttempts = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "payment_attempts_total",
		Help: "Total payment attempts by channel and outcome",
	}, []string{"channel", "outcome"})

	PaymentDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "payment_gateway_duration_seconds",
		Help:    "Payment gateway call duration in seconds",
		Buckets: []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5},
	}, []string{"channel"})

	ReconciliationRecords = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "reconciliation_records_total",
		Help: "Total reconciliation records processed",
	}, []string{"mismatch"})

	HTTPRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total HTTP requests by method, path, and status code",
	}, []string{"method", "path", "status_code"})

	HTTPRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request duration in seconds",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
	}, []string{"method", "path"})

	WorkerPollCycles = promauto.NewCounter(prometheus.CounterOpts{
		Name: "worker_poll_cycles_total",
		Help: "Total worker poll cycles executed",
	})

	WorkerDisbursementsPickedUp = promauto.NewCounter(prometheus.CounterOpts{
		Name: "worker_disbursements_picked_up_total",
		Help: "Total disbursements picked up by the worker for processing",
	})

	ActiveDisbursements = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "active_disbursements",
		Help: "Current number of disbursements by status",
	}, []string{"status"})
)
