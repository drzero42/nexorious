package main

import (
	"testing"

	"github.com/riverqueue/river"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// Every queue a job kind names must be registered, or its jobs never run.
// The store-link queue has one worker: PlayStation resolves one title at a
// time anyway, and a lookup never takes a worker from a sync's matching.
func TestRiverConfig_RegistersDedicatedQueues(t *testing.T) {
	cfg := &config.Config{WorkerCount: 4, MetadataRefreshWorkers: 1}
	obs := &observability.Providers{MeterProvider: metricnoop.NewMeterProvider(), TracerProvider: tracenoop.NewTracerProvider()}
	queues := newRiverConfig(cfg, obs, river.NewWorkers(), nil).Queues
	for queue, want := range map[string]int{
		river.QueueDefault:          4,
		tasks.QueueMetadataRefresh:  1,
		tasks.QueueStoreLinkRefresh: 1,
	} {
		q, ok := queues[queue]
		if !ok {
			t.Errorf("queue %q is not registered", queue)
			continue
		}
		if q.MaxWorkers != want {
			t.Errorf("queue %q MaxWorkers = %d, want %d", queue, q.MaxWorkers, want)
		}
	}
}
