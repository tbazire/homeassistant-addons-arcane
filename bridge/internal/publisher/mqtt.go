// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 Tommy Bazire

// Package publisher wraps the paho MQTT client. Everything is published
// with QoS 1 and retained, so Home Assistant (and any other subscriber)
// immediately receives the last known state on (re)connect. Availability
// follows an LWT on <topic_prefix>/bridge/status: the broker publishes
// "offline" if the bridge dies without a clean disconnect.
package publisher

import (
	"fmt"
	"log"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/tbazire/homeassistant-addons-arcane/bridge/internal/config"
)

type Publisher struct {
	client      mqtt.Client
	statusTopic string
}

// New builds (but does not start) the MQTT client. The broker address is
// the only required piece; username/password are optional.
func New(cfg *config.Config) *Publisher {
	scheme := "tcp"
	if cfg.MQTTSSL {
		scheme = "ssl" // system CA store (ca-certificates installed in the image)
	}
	statusTopic := cfg.MQTTTopicPrefix + "/bridge/status"

	opts := mqtt.NewClientOptions().
		AddBroker(fmt.Sprintf("%s://%s:%d", scheme, cfg.MQTTHost, cfg.MQTTPort)).
		SetClientID(cfg.MQTTClientID).
		SetKeepAlive(30*time.Second).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(15*time.Second).
		SetWill(statusTopic, "offline", 1, true).
		SetCleanSession(true)
	if cfg.MQTTUsername != "" {
		opts.SetUsername(cfg.MQTTUsername)
		if cfg.MQTTPassword != "" {
			opts.SetPassword(cfg.MQTTPassword)
		}
	}
	opts.OnConnect = func(c mqtt.Client) {
		// Republish the retained "online" birth message on every (re)connect.
		t := c.Publish(statusTopic, 1, true, "online")
		if !t.WaitTimeout(10*time.Second) || t.Error() != nil {
			log.Printf("[warn] failed to publish bridge status: %v", t.Error())
		}
	}
	opts.OnConnectionLost = func(_ mqtt.Client, err error) {
		log.Printf("[warn] MQTT connection lost: %v", err)
	}

	return &Publisher{client: mqtt.NewClient(opts), statusTopic: statusTopic}
}

// Connect starts the client and waits (bounded by ctx) for the first
// successful connection. paho keeps retrying in the background afterwards.
func (p *Publisher) Connect(ctx <-chan struct{}) error {
	t := p.client.Connect()
	if !t.WaitTimeout(30*time.Second) || t.Error() != nil {
		// Not fatal: paho keeps retrying (ConnectRetry). Log and continue;
		// publishes are skipped while offline.
		log.Printf("[warn] MQTT not connected yet (retrying in background): %v", t.Error())
	}
	deadline := time.After(60 * time.Second)
	for {
		if p.client.IsConnectionOpen() {
			return nil
		}
		select {
		case <-ctx:
			return fmt.Errorf("shutting down before MQTT connected")
		case <-deadline:
			return fmt.Errorf("MQTT broker unreachable (still retrying in background)")
		case <-time.After(2 * time.Second):
		}
	}
}

// Publish sends a retained QoS-1 message; skipped with a warning while
// the connection is down (retained broker state keeps HA coherent).
func (p *Publisher) Publish(topic string, payload []byte) {
	if !p.client.IsConnectionOpen() {
		log.Printf("[warn] MQTT offline, skipping publish to %s", topic)
		return
	}
	t := p.client.Publish(topic, 1, true, payload)
	if !t.WaitTimeout(10*time.Second) || t.Error() != nil {
		log.Printf("[warn] publish to %s failed: %v", topic, t.Error())
	}
}

// Close performs a clean shutdown: retained "offline" (matching the LWT
// semantics) then a short disconnect grace.
func (p *Publisher) Close() {
	t := p.client.Publish(p.statusTopic, 1, true, "offline")
	_ = t.WaitTimeout(5 * time.Second)
	p.client.Disconnect(250)
}
