"""Unit tests for MQTT telemetry publishing without a real broker."""

import json
import unittest

from lapsesense_sim.publisher import MQTTTelemetryPublisher, telemetry_topic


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
    def test_machine_topic_is_versioned_and_scoped(self):
        self.assertEqual(
            telemetry_topic("MACHINE-001"),
            "lapsesense/v1/machines/MACHINE-001/telemetry",
        )

    def test_machine_topic_rejects_wildcards_and_slashes(self):
        for machine_id in ("MACHINE/001", "MACHINE+", "MACHINE#"):
            with self.subTest(machine_id=machine_id):
                with self.assertRaises(ValueError):
                    telemetry_topic(machine_id)

    def test_publishes_json_to_configured_topic(self):
        client = FakeMQTTClient()
        publisher = MQTTTelemetryPublisher(
            topic=telemetry_topic("MACHINE-001"),
            qos=1,
            client=client,
        )
        event = {
            "schema_version": 1,
            "event_id": "018f3e2a-7b4c-7d91-8e6f-1234567890ab",
            "run_id": "018f3e2a-7b4c-7d91-8e6f-1234567890cd",
            "machine_id": "MACHINE-001",
            "sequence": 1,
            "sensors": {"temperature_c": 62.5},
        }

        publisher.publish(event)
        publisher.publish(event)

        topic, payload, qos = client.messages[0]
        self.assertEqual(topic, "lapsesense/v1/machines/MACHINE-001/telemetry")
        self.assertEqual(json.loads(payload), event)
        self.assertEqual(client.messages[0], client.messages[1])
        self.assertEqual(qos, 1)

    def test_connects_to_configured_broker(self):
        client = FakeMQTTClient()
        MQTTTelemetryPublisher(
            topic=telemetry_topic("MACHINE-001"),
            host="broker.local",
            port=1884,
            client=client,
        )

        self.assertEqual(client.connected_to, ("broker.local", 1884, 60))
        self.assertTrue(client.started)

    def test_close_disconnects_and_stops_network_loop(self):
        client = FakeMQTTClient()
        publisher = MQTTTelemetryPublisher(
            topic=telemetry_topic("MACHINE-001"),
            client=client,
        )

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
