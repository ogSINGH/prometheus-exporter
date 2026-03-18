package main

import (
	"context"
	"fmt"
	"time"

	"github.com/open-telemetry/opentelemetry-collector-contrib/exporter/prometheusremotewriteexporter"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/config/confighttp"
	"go.opentelemetry.io/collector/exporter"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/pmetric"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	nooptrace "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
)

// MetricPoint is a single scraped metric value.
type MetricPoint struct {
	Name      string
	Help      string
	Labels    map[string]string
	Value     float64
	Timestamp time.Time
}

// MimirWriter sends pmetric.Metrics to Mimir via Prometheus Remote Write.
type MimirWriter struct {
	exp      exporter.Metrics
	endpoint string
}

// nopHost satisfies component.Host without any extensions.
type nopHost struct{}

func (h *nopHost) GetFactory(kind component.Kind, componentType component.Type) component.Factory {
	return nil
}

func (h *nopHost) GetExtensions() map[component.ID]component.Component {
	return nil
}

// MimirConfig holds configuration for the writer.
type MimirConfig struct {
	// Endpoint is the Mimir remote-write URL, e.g. http://mimir:9009/api/v1/push.
	Endpoint string

	// ExternalLabels are added to every time series.
	ExternalLabels map[string]string

	// Namespace is an optional prefix prepended to every metric name.
	Namespace string

	// Logger is optional; a no-op logger is used when nil.
	Logger *zap.Logger
}

// NewMimirWriter creates and starts a MimirWriter.
func NewMimirWriter(ctx context.Context, cfg MimirConfig) (*MimirWriter, error) {
	if cfg.Endpoint == "" {
		return nil, fmt.Errorf("MimirConfig.Endpoint must not be empty")
	}

	logger := cfg.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	factory := prometheusremotewriteexporter.NewFactory()

	expCfg := factory.CreateDefaultConfig().(*prometheusremotewriteexporter.Config)
	expCfg.ClientConfig = confighttp.ClientConfig{
		Endpoint: cfg.Endpoint,
	}
	if cfg.ExternalLabels != nil {
		expCfg.ExternalLabels = cfg.ExternalLabels
	}
	if cfg.Namespace != "" {
		expCfg.Namespace = cfg.Namespace
	}

	set := exporter.Settings{
		ID: component.NewID(component.MustNewType("prometheusremotewrite")),
		TelemetrySettings: component.TelemetrySettings{
			Logger:         logger,
			TracerProvider: nooptrace.NewTracerProvider(),
			MeterProvider:  noopmetric.NewMeterProvider(),
		},
		BuildInfo: component.NewDefaultBuildInfo(),
	}

	exp, err := factory.CreateMetrics(ctx, set, expCfg)
	if err != nil {
		return nil, fmt.Errorf("create prw exporter: %w", err)
	}

	if err := exp.Start(ctx, &nopHost{}); err != nil {
		return nil, fmt.Errorf("start prw exporter: %w", err)
	}

	return &MimirWriter{exp: exp, endpoint: cfg.Endpoint}, nil
}

// Write converts MetricPoints to pmetric.Metrics and pushes them to Mimir.
func (w *MimirWriter) Write(ctx context.Context, points []MetricPoint) error {
	if len(points) == 0 {
		return nil
	}
	return w.exp.ConsumeMetrics(ctx, buildMetrics(points))
}

// WriteMetrics pushes a pre-built pmetric.Metrics directly — useful when you
// already have OTel metric data from another pipeline stage.
func (w *MimirWriter) WriteMetrics(ctx context.Context, md pmetric.Metrics) error {
	return w.exp.ConsumeMetrics(ctx, md)
}

// Shutdown flushes pending data and releases resources.
func (w *MimirWriter) Shutdown(ctx context.Context) error {
	return w.exp.Shutdown(ctx)
}

// buildMetrics converts a slice of MetricPoints into a pmetric.Metrics payload.
// Each point becomes a Gauge data point (suitable for instantaneous readings).
func buildMetrics(points []MetricPoint) pmetric.Metrics {
	md := pmetric.NewMetrics()
	rm := md.ResourceMetrics().AppendEmpty()
	rm.Resource().Attributes().PutStr("service.name", "aruba-silverpeak-edgeconnect")

	sm := rm.ScopeMetrics().AppendEmpty()
	sm.Scope().SetName("aruba-silverpeak-scraper")
	sm.Scope().SetVersion("v1.0.0")

	for _, p := range points {
		m := sm.Metrics().AppendEmpty()
		m.SetName(p.Name)
		if p.Help != "" {
			m.SetDescription(p.Help)
		}

		dp := m.SetEmptyGauge().DataPoints().AppendEmpty()

		for k, v := range p.Labels {
			dp.Attributes().PutStr(k, v)
		}

		dp.SetDoubleValue(p.Value)

		ts := p.Timestamp
		if ts.IsZero() {
			ts = time.Now()
		}
		dp.SetTimestamp(pcommon.NewTimestampFromTime(ts))
		dp.SetStartTimestamp(pcommon.NewTimestampFromTime(ts))
	}

	return md
}
