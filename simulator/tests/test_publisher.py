"""Unit tests for MQTT telemetry publishing without a real broker."""

import json
import unittest

from lapsesense_sim.publisher import MQTTTelemetryPublisher


class FakePublishResult:
    def __init__(self):
        self.waited = False

    def wait_for_publish(self, timeout=None):
        self.waited = True

    def is_published(self):
        return self.waited


class FakeMQTTClient:
    def __init__(self):
        self.connected_to = None
        self.started = False
        self.stopped = False
        self.disconnected = False
        self.messages = []

    def connect(self, host, port, keepalive=60):
        self.connected_to = (host, port, keepalive)

    def loop_start(self):
        self.started = True

    def publish(self, topic, payload, qos=0):
        self.messages.append((topic, payload, qos))
        return FakePublishResult()

    def disconnect(self):
        self.disconnected = True

    def loop_stop(self):
        self.stopped = True


class MQTTTelemetryPublisherTests(unittest.TestCase):
    def test_publishes_json_to_configured_topic(self):
        client = FakeMQTTClient()
        publisher = MQTTTelemetryPublisher(
            topic="lapsesense/machines/MACHINE-001/telemetry",
            qos=1,
            client=client,
        )
        event = {
            "machine_id": "MACHINE-001",
            "sequence": 1,
            "sensors": {"temperature_c": 62.5},
        }

        publisher.publish(event)

        topic, payload, qos = client.messages[0]
        self.assertEqual(topic, "lapsesense/machines/MACHINE-001/telemetry")
        self.assertEqual(json.loads(payload), event)
        self.assertEqual(qos, 1)

    def test_connects_to_configured_broker(self):
        client = FakeMQTTClient()
        MQTTTelemetryPublisher(host="broker.local", port=1884, client=client)

        self.assertEqual(client.connected_to, ("broker.local", 1884, 60))
        self.assertTrue(client.started)

    def test_close_disconnects_and_stops_network_loop(self):
        client = FakeMQTTClient()
        publisher = MQTTTelemetryPublisher(client=client)

        publisher.close()

        self.assertTrue(client.disconnected)
        self.assertTrue(client.stopped)

    def test_rejects_invalid_qos(self):
        with self.assertRaises(ValueError):
            MQTTTelemetryPublisher(qos=3, client=FakeMQTTClient())

    def test_rejects_empty_topic(self):
        with self.assertRaises(ValueError):
            MQTTTelemetryPublisher(topic=" ", client=FakeMQTTClient())


if __name__ == "__main__":
    unittest.main()
