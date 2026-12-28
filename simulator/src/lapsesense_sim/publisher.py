"""MQTT telemetry publisher for LapseSense."""

import json


class MQTTTelemetryPublisher:
    """Publish telemetry dictionaries to an MQTT topic.

    The MQTT client is injected optionally to make this class testable without
    a running broker. The Paho dependency is imported only when a real client
    is required.
    """

    def __init__(
        self,
        host="127.0.0.1",
        port=1883,
        topic="lapsesense/machines/telemetry",
        client_id="lapsesense-simulator",
        qos=1,
        client=None,
    ):
        if not topic or not topic.strip():
            raise ValueError("MQTT topic must be a non-empty string")
        if qos not in (0, 1, 2):
            raise ValueError("MQTT QoS must be 0, 1, or 2")
        if not 1 <= port <= 65535:
            raise ValueError("MQTT port must be between 1 and 65535")

        if client is None:
            try:
                import paho.mqtt.client as mqtt
            except ImportError as exc:
                raise RuntimeError(
                    "MQTT support requires the optional dependency. "
                    "Install it with: python -m pip install -e "
                    ".[mqtt] from the simulator directory."
                ) from exc

            client = mqtt.Client(
                callback_api_version=mqtt.CallbackAPIVersion.VERSION2,
                client_id=client_id,
            )

        self.client = client
        self.topic = topic
        self.qos = qos
        self.client.connect(host, port, keepalive=60)
        self.client.loop_start()

    def publish(self, telemetry):
        """Serialize and publish one telemetry event."""
        payload = json.dumps(telemetry, separators=(",", ":"))
        result = self.client.publish(self.topic, payload, qos=self.qos)

        result.wait_for_publish(timeout=10)

        if not result.is_published():
            raise TimeoutError("MQTT publish did not complete within 10 seconds")

    def close(self):
        """Disconnect cleanly and stop the network loop."""
        self.client.disconnect()
        self.client.loop_stop()
