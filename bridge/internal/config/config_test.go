// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 Tommy Bazire

package config

import (
	"testing"
	"time"
)

func setenvs(t *testing.T, kv map[string]string) {
	t.Helper()
	for k, v := range kv {
		t.Setenv(k, v)
	}
}

func TestLoadDefaults(t *testing.T) {
	setenvs(t, map[string]string{
		"MQTT_HOST":             "core-mosquitto",
		"BRIDGE_ARCANE_API_KEY": "arc_test",
	})
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.MQTTPort != 1883 {
		t.Errorf("MQTTPort = %d, want 1883", c.MQTTPort)
	}
	if c.MQTTDiscoveryPrefix != "homeassistant" {
		t.Errorf("discovery prefix = %q", c.MQTTDiscoveryPrefix)
	}
	if c.MQTTTopicPrefix != "arcane" {
		t.Errorf("topic prefix = %q", c.MQTTTopicPrefix)
	}
	if c.MQTTClientID != "arcane-mqtt" {
		t.Errorf("client id = %q", c.MQTTClientID)
	}
	if c.ArcaneURL != "http://127.0.0.1:3552" {
		t.Errorf("arcane url = %q", c.ArcaneURL)
	}
	if c.PollInterval != 900*time.Second {
		t.Errorf("poll interval = %v, want 900s", c.PollInterval)
	}
	if c.ExpireAfter != 2700 {
		t.Errorf("expire_after = %d, want 2700", c.ExpireAfter)
	}
}

func TestLoadPollFloor(t *testing.T) {
	setenvs(t, map[string]string{
		"MQTT_HOST":             "b",
		"BRIDGE_ARCANE_API_KEY": "arc_x",
		"BRIDGE_POLL_SECONDS":   "30", // below the conservative floor
	})
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.PollInterval != 300*time.Second {
		t.Errorf("poll interval = %v, want floored 300s", c.PollInterval)
	}
}

func TestLoadMissingRequired(t *testing.T) {
	if _, err := Load(); err == nil {
		t.Fatal("expected error with no MQTT_HOST and no API key")
	}
	setenvs(t, map[string]string{"MQTT_HOST": "broker"})
	if _, err := Load(); err == nil {
		t.Fatal("expected error without BRIDGE_ARCANE_API_KEY")
	}
	setenvs(t, map[string]string{"MQTT_HOST": "", "BRIDGE_ARCANE_API_KEY": "arc_x"})
	if _, err := Load(); err == nil {
		t.Fatal("expected error without MQTT_HOST")
	}
}

func TestLoadSSLAndCredentials(t *testing.T) {
	setenvs(t, map[string]string{
		"MQTT_HOST":             "broker.local",
		"MQTT_PORT":             "8883",
		"MQTT_USERNAME":         "mqtt-user",
		"MQTT_PASSWORD":         "mqtt-pass",
		"MQTT_SSL":              "true",
		"BRIDGE_ARCANE_API_KEY": "arc_k",
	})
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !c.MQTTSSL || c.MQTTPort != 8883 || c.MQTTUsername != "mqtt-user" || c.MQTTPassword != "mqtt-pass" {
		t.Errorf("TLS/credentials not loaded correctly: %+v", c)
	}
}
