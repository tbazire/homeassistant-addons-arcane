// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 Tommy Bazire

package discovery

import (
	"encoding/json"
	"testing"

	"github.com/tbazire/homeassistant-addons-arcane/bridge/internal/config"
)

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	t.Setenv("MQTT_HOST", "broker")
	t.Setenv("BRIDGE_ARCANE_API_KEY", "arc_x")
	c, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	return c
}

func TestAllTopicsAndPayloads(t *testing.T) {
	cfg := testConfig(t)
	all := All(cfg)
	if len(all) != 8 {
		t.Fatalf("got %d sensors, want 8", len(all))
	}

	topic := "homeassistant/sensor/arcane_mqtt/arcane_vuln_total/config"
	raw, ok := all[topic]
	if !ok {
		t.Fatalf("missing %s (have: %v)", topic, keys(all))
	}
	var s Sensor
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if s.StateTopic != "arcane/vulnerabilities/total" {
		t.Errorf("state_topic = %q", s.StateTopic)
	}
	if s.UniqueID != "arcane_vuln_total" {
		t.Errorf("unique_id = %q", s.UniqueID)
	}
	if s.JSONAttributesTopic != "arcane/vulnerabilities/environments" {
		t.Errorf("attributes topic = %q", s.JSONAttributesTopic)
	}
	if s.AvailabilityTopic != "arcane/bridge/status" {
		t.Errorf("availability topic = %q", s.AvailabilityTopic)
	}
	if s.PayloadAvailable != "online" || s.PayloadNotAvailable != "offline" {
		t.Errorf("availability payloads = %q/%q", s.PayloadAvailable, s.PayloadNotAvailable)
	}
	if s.ExpireAfter == 0 || s.QoS != 1 {
		t.Errorf("expire_after=%d qos=%d", s.ExpireAfter, s.QoS)
	}
	if len(s.Device.Identifiers) != 1 || s.Device.Identifiers[0] != "arcane-addon" || s.Device.Name != "Arcane" {
		t.Errorf("device = %+v", s.Device)
	}

	ts, ok := all["homeassistant/sensor/arcane_mqtt/arcane_vuln_last_computed/config"]
	if !ok {
		t.Fatal("missing last_computed sensor")
	}
	var lc Sensor
	if err := json.Unmarshal(ts, &lc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if lc.DeviceClass != "timestamp" {
		t.Errorf("last_computed device_class = %q", lc.DeviceClass)
	}
}

func TestTopicsUseCustomPrefixes(t *testing.T) {
	t.Setenv("MQTT_TOPIC_PREFIX", "myarcane")
	t.Setenv("MQTT_DISCOVERY_PREFIX", "custom_disc")
	cfg := testConfig(t)
	all := All(cfg)
	want := "custom_disc/sensor/arcane_mqtt/arcane_vuln_critical/config"
	if _, ok := all[want]; !ok {
		t.Fatalf("missing %s", want)
	}
	var s Sensor
	if err := json.Unmarshal(all[want], &s); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if s.StateTopic != "myarcane/vulnerabilities/critical" {
		t.Errorf("state_topic = %q", s.StateTopic)
	}
	if s.AvailabilityTopic != "myarcane/bridge/status" {
		t.Errorf("availability topic = %q", s.AvailabilityTopic)
	}
}

func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
