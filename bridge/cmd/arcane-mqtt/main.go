// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 Tommy Bazire

// arcane-mqtt: read-only bridge between Arcane's REST API and Home
// Assistant's MQTT Discovery. It polls the vulnerability summaries of
// every active environment (GET requests only — it never mutates Arcane
// state) and publishes them to MQTT for a single "Arcane" device.
//
// The bridge runs as an unprivileged user inside the add-on container and
// reaches Arcane over loopback only. Secrets (API key, MQTT password)
// arrive through the environment and are never logged.
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/tbazire/homeassistant-addons-arcane/bridge/internal/arcane"
	"github.com/tbazire/homeassistant-addons-arcane/bridge/internal/config"
	"github.com/tbazire/homeassistant-addons-arcane/bridge/internal/discovery"
	"github.com/tbazire/homeassistant-addons-arcane/bridge/internal/publisher"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("[arcane-mqtt] ")

	cfg, err := config.Load()
	if err != nil {
		log.Printf("[error] %v", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	api := arcane.New(cfg.ArcaneURL, cfg.ArcaneAPIKey)
	pub := publisher.New(cfg)

	if err := pub.Connect(ctx.Done()); err != nil {
		log.Printf("[warn] %v", err)
	}

	// Announce all entities once (retained — no need to re-announce).
	configs := discovery.All(cfg)
	for topic, payload := range configs {
		pub.Publish(topic, payload)
	}
	log.Printf("[info] discovery announced (%d sensors, device: Arcane)", len(configs))

	poll(ctx, cfg, api, pub)

	ticker := time.NewTicker(cfg.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Printf("[info] shutting down (clean disconnect)")
			pub.Close()
			return
		case <-ticker.C:
			poll(ctx, cfg, api, pub)
		}
	}
}

// poll fetches the vulnerability summary of every active environment,
// aggregates them and publishes the states. Per-environment failures are
// logged and skipped: one unreachable agent must never take the whole
// device down, and previous retained states keep HA coherent.
func poll(ctx context.Context, cfg *config.Config, api *arcane.Client, pub *publisher.Publisher) {
	envs, err := api.Environments(ctx)
	if err != nil {
		log.Printf("[warn] cannot list environments: %v", err)
		return
	}

	var (
		agg                       arcane.SeveritySummary
		actionable, images, scans int
		reported                  int
		attributes                = map[string]map[string]any{}
	)
	for _, env := range envs {
		sum, err := api.VulnerabilitySummary(ctx, env.ID)
		if err != nil {
			// Expected with the add-on guard off: the local environment
			// ("0") is then disabled and refuses the request.
			log.Printf("[warn] environment %q (%s): %v", env.Name, env.ID, err)
			continue
		}
		reported++
		if sum.Summary != nil {
			agg.Critical += sum.Summary.Critical
			agg.High += sum.Summary.High
			agg.Medium += sum.Summary.Medium
			agg.Low += sum.Summary.Low
			agg.Unknown += sum.Summary.Unknown
			agg.Total += sum.Summary.Total
		}
		actionable += sum.ActionableCount
		images += sum.TotalImages
		scans += sum.ScannedImages
		attributes[env.Name] = map[string]any{
			"critical":      sev(sum, "critical"),
			"high":          sev(sum, "high"),
			"medium":        sev(sum, "medium"),
			"low":           sev(sum, "low"),
			"unknown":       sev(sum, "unknown"),
			"total":         sev(sum, "total"),
			"actionable":    sum.ActionableCount,
			"totalImages":   sum.TotalImages,
			"scannedImages": sum.ScannedImages,
		}
	}

	base := cfg.MQTTTopicPrefix + "/vulnerabilities"
	num := func(n int) []byte { return []byte(strconv.Itoa(n)) }
	pub.Publish(base+"/total", num(agg.Total))
	pub.Publish(base+"/actionable", num(actionable))
	pub.Publish(base+"/critical", num(agg.Critical))
	pub.Publish(base+"/high", num(agg.High))
	pub.Publish(base+"/medium", num(agg.Medium))
	pub.Publish(base+"/low", num(agg.Low))
	pub.Publish(base+"/unknown", num(agg.Unknown))
	pub.Publish(base+"/last_computed", []byte(time.Now().UTC().Format(time.RFC3339)))
	if attrs, err := json.Marshal(attributes); err == nil {
		pub.Publish(base+"/environments", attrs)
	}

	log.Printf("[info] published: %d/%d environment(s), vulnerabilities total=%d (critical=%d high=%d medium=%d low=%d unknown=%d), actionable=%d",
		reported, len(envs), agg.Total, agg.Critical, agg.High, agg.Medium, agg.Low, agg.Unknown, actionable)
}

func sev(s *arcane.EnvSummary, field string) int {
	if s == nil || s.Summary == nil {
		return 0
	}
	switch field {
	case "critical":
		return s.Summary.Critical
	case "high":
		return s.Summary.High
	case "medium":
		return s.Summary.Medium
	case "low":
		return s.Summary.Low
	case "unknown":
		return s.Summary.Unknown
	case "total":
		return s.Summary.Total
	default:
		return 0
	}
}
