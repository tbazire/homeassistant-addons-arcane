// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 Tommy Bazire

// Package discovery builds the Home Assistant MQTT Discovery payloads for
// the vulnerability sensors. All entities belong to a single device and
// share one availability topic (the bridge LWT) plus an expire_after
// window: a dead or stalled bridge makes every sensor "unavailable"
// instead of showing stale counts forever.
package discovery

import (
	"encoding/json"
	"fmt"

	"github.com/tbazire/homeassistant-addons-arcane/bridge/internal/config"
)

// Device describes the single HA device all sensors attach to.
type Device struct {
	Identifiers  []string `json:"identifiers"`
	Name         string   `json:"name"`
	Manufacturer string   `json:"manufacturer"`
	Model        string   `json:"model"`
}

// Sensor is one HA sensor entity configuration payload.
type Sensor struct {
	Name                string `json:"name"`
	UniqueID            string `json:"unique_id"`
	StateTopic          string `json:"state_topic"`
	Icon                string `json:"icon,omitempty"`
	Unit                string `json:"unit_of_measurement,omitempty"`
	DeviceClass         string `json:"device_class,omitempty"`
	StateClass          string `json:"state_class,omitempty"`
	JSONAttributesTopic string `json:"json_attributes_topic,omitempty"`
	AvailabilityTopic   string `json:"availability_topic"`
	PayloadAvailable    string `json:"payload_available"`
	PayloadNotAvailable string `json:"payload_not_available"`
	ExpireAfter         int    `json:"expire_after"`
	QoS                 int    `json:"qos"`
	Device              Device `json:"device"`
}

const deviceIdentifier = "arcane-addon"

func device() Device {
	return Device{
		Identifiers:  []string{deviceIdentifier},
		Name:         "Arcane",
		Manufacturer: "tbazire",
		Model:        "Arcane add-on (Docker management)",
	}
}

func base(cfg *config.Config) (Sensor, string) {
	statePrefix := cfg.MQTTTopicPrefix + "/vulnerabilities"
	s := Sensor{
		AvailabilityTopic:   cfg.MQTTTopicPrefix + "/bridge/status",
		PayloadAvailable:    "online",
		PayloadNotAvailable: "offline",
		ExpireAfter:         cfg.ExpireAfter,
		QoS:                 1,
		Device:              device(),
	}
	return s, statePrefix
}

func severityIcon(sev string) string {
	switch sev {
	case "critical":
		return "mdi:alert-octagon"
	case "high":
		return "mdi:alert"
	case "medium":
		return "mdi:alert-outline"
	case "low":
		return "mdi:information-outline"
	default: // unknown
		return "mdi:help-circle-outline"
	}
}

// All returns every sensor config with its discovery topic
// (<discovery_prefix>/sensor/arcane_mqtt/<unique_id>/config).
func All(cfg *config.Config) map[string][]byte {
	s, statePrefix := base(cfg)

	type spec struct {
		name, uid, topic, icon, class, stateClass string
		attributes                                bool
	}
	specs := []spec{
		{"Vulnerabilities (total)", "arcane_vuln_total", "total", "mdi:bug", "", "measurement", true},
		{"Actionable vulnerabilities", "arcane_vuln_actionable", "actionable", "mdi:alert-decagram", "", "measurement", false},
		{"Critical vulnerabilities", "arcane_vuln_critical", "critical", severityIcon("critical"), "", "measurement", false},
		{"High vulnerabilities", "arcane_vuln_high", "high", severityIcon("high"), "", "measurement", false},
		{"Medium vulnerabilities", "arcane_vuln_medium", "medium", severityIcon("medium"), "", "measurement", false},
		{"Low vulnerabilities", "arcane_vuln_low", "low", severityIcon("low"), "", "measurement", false},
		{"Unknown-severity vulnerabilities", "arcane_vuln_unknown", "unknown", severityIcon("unknown"), "", "measurement", false},
		{"Vulnerabilities last update", "arcane_vuln_last_computed", "last_computed", "mdi:clock-check-outline", "timestamp", "", false},
	}

	out := make(map[string][]byte, len(specs))
	for _, sp := range specs {
		s2 := s
		s2.Name = sp.name
		s2.UniqueID = sp.uid
		s2.StateTopic = statePrefix + "/" + sp.topic
		s2.Icon = sp.icon
		s2.DeviceClass = sp.class
		s2.StateClass = sp.stateClass
		if sp.attributes {
			s2.JSONAttributesTopic = statePrefix + "/environments"
		}
		payload, err := json.Marshal(s2)
		if err != nil {
			// Structs here contain only plain strings and ints; this can
			// not fail in practice, but never panic on it either.
			continue
		}
		topic := fmt.Sprintf("%s/sensor/arcane_mqtt/%s/config", cfg.MQTTDiscoveryPrefix, sp.uid)
		out[topic] = payload
	}
	return out
}
