// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 Tommy Bazire

// Package config loads the MQTT bridge configuration from the environment.
// Every value is exported by the s6 run script from the add-on options
// (bashio reads /data/options.json as root before dropping privileges):
// secrets only ever travel through the process environment — never on a
// command line, never in a log line.
package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config carries everything the bridge needs. Fields are grouped by
// destination: MQTT broker, HA discovery, and the Arcane API client.
type Config struct {
	MQTTHost            string
	MQTTPort            int
	MQTTUsername        string
	MQTTPassword        string
	MQTTSSL             bool
	MQTTDiscoveryPrefix string // HA discovery prefix (default: homeassistant)
	MQTTTopicPrefix     string // state topic prefix   (default: arcane)
	MQTTClientID        string

	ArcaneURL    string // Arcane API base URL (loopback inside the container)
	ArcaneAPIKey string // X-Api-Key value (Monitor-role personal key)
	PollInterval time.Duration

	// ExpireAfter is the HA-side availability timeout: sensors report
	// "unavailable" if no state update arrives within this window. It is
	// deliberately 3× the poll interval so one missed poll never flags
	// the sensors, but a dead or stalled bridge does.
	ExpireAfter int
}

// Load builds the configuration from the environment. Missing mandatory
// values are an error (fail fast, before any network connection).
func Load() (*Config, error) {
	c := &Config{
		MQTTHost:            os.Getenv("MQTT_HOST"),
		MQTTPort:            envInt("MQTT_PORT", 1883),
		MQTTUsername:        os.Getenv("MQTT_USERNAME"),
		MQTTPassword:        os.Getenv("MQTT_PASSWORD"),
		MQTTSSL:             envBool("MQTT_SSL"),
		MQTTDiscoveryPrefix: envDefault("MQTT_DISCOVERY_PREFIX", "homeassistant"),
		MQTTTopicPrefix:     envDefault("MQTT_TOPIC_PREFIX", "arcane"),
		MQTTClientID:        envDefault("MQTT_CLIENT_ID", "arcane-mqtt"),
		ArcaneURL:           envDefault("BRIDGE_ARCANE_URL", "http://127.0.0.1:3552"),
		ArcaneAPIKey:        os.Getenv("BRIDGE_ARCANE_API_KEY"),
	}

	poll := envInt("BRIDGE_POLL_SECONDS", 900)
	if poll < 300 {
		// Floor: stay conservative with the upstream API (an uncertain,
		// optional rate limiter exists upstream; 5 minutes minimum).
		poll = 300
	}
	c.PollInterval = time.Duration(poll) * time.Second
	c.ExpireAfter = int(c.PollInterval/time.Second) * 3

	var errs []error
	if strings.TrimSpace(c.MQTTHost) == "" {
		errs = append(errs, errors.New("MQTT_HOST is required (the run script must resolve the broker)"))
	}
	if strings.TrimSpace(c.ArcaneAPIKey) == "" {
		errs = append(errs, errors.New("BRIDGE_ARCANE_API_KEY is required"))
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return c, nil
}

func envDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
