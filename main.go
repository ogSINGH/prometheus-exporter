package main

import (
	"context"
	"log"
	"os"
	"time"

	"go.uber.org/zap"
)

func main() {
	ctx := context.Background()

	// -------------------------------------------------------------------
	// Configuration — override via environment variables in production.
	// -------------------------------------------------------------------
	endpoint := getenv("MIMIR_ENDPOINT", "http://localhost:9009/api/v1/push")
	cluster := getenv("CLUSTER", "prod")
	region := getenv("REGION", "us-east-1")

	logger, err := zap.NewProduction()
	if err != nil {
		log.Fatalf("failed to build logger: %v", err)
	}
	defer logger.Sync() //nolint:errcheck

	// -------------------------------------------------------------------
	// Create the Mimir writer.
	// -------------------------------------------------------------------
	writer, err := NewMimirWriter(ctx, MimirConfig{
		Endpoint: endpoint,
		// ExternalLabels are appended to every time series sent to Mimir.
		ExternalLabels: map[string]string{
			"cluster": cluster,
			"region":  region,
		},
		// Namespace prefixes every metric name, e.g. "edgeconnect_uptime_seconds"
		// becomes "aruba_edgeconnect_uptime_seconds".
		Namespace: "aruba",
		Logger:    logger,
	})
	if err != nil {
		log.Fatalf("failed to create mimir writer: %v", err)
	}
	defer func() {
		if err := writer.Shutdown(ctx); err != nil {
			logger.Error("shutdown error", zap.Error(err))
		}
	}()

	// -------------------------------------------------------------------
	// Build metric points — replace this block with your actual scrape
	// results from the Aruba Silverpeak EdgeConnect API.
	// -------------------------------------------------------------------
	now := time.Now()

	points := []MetricPoint{
		{
			Name:  "edgeconnect_uptime_seconds",
			Help:  "Uptime of the EdgeConnect appliance in seconds",
			Labels: map[string]string{
				"device": "ec-01",
				"site":   "hq",
			},
			Value:     86400,
			Timestamp: now,
		},
		{
			Name:  "edgeconnect_wan_tx_bytes_total",
			Help:  "Total bytes transmitted on WAN interface",
			Labels: map[string]string{
				"device":    "ec-01",
				"interface": "wan0",
			},
			Value:     1_048_576,
			Timestamp: now,
		},
		{
			Name:  "edgeconnect_wan_rx_bytes_total",
			Help:  "Total bytes received on WAN interface",
			Labels: map[string]string{
				"device":    "ec-01",
				"interface": "wan0",
			},
			Value:     524_288,
			Timestamp: now,
		},
		{
			Name:  "edgeconnect_tunnel_latency_ms",
			Help:  "Tunnel RTT latency in milliseconds",
			Labels: map[string]string{
				"device": "ec-01",
				"tunnel": "tunnel-0",
			},
			Value:     12.5,
			Timestamp: now,
		},
		{
			Name:  "edgeconnect_tunnel_loss_ratio",
			Help:  "Packet loss ratio on tunnel (0.0–1.0)",
			Labels: map[string]string{
				"device": "ec-01",
				"tunnel": "tunnel-0",
			},
			Value:     0.002,
			Timestamp: now,
		},
		{
			Name:  "edgeconnect_cpu_utilization_ratio",
			Help:  "CPU utilization of the EdgeConnect appliance (0.0–1.0)",
			Labels: map[string]string{
				"device": "ec-01",
			},
			Value:     0.35,
			Timestamp: now,
		},
	}

	// -------------------------------------------------------------------
	// Push to Mimir.
	// -------------------------------------------------------------------
	if err := writer.Write(ctx, points); err != nil {
		log.Fatalf("failed to write metrics: %v", err)
	}

	logger.Info("metrics written successfully",
		zap.Int("count", len(points)),
		zap.String("endpoint", endpoint),
	)
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
