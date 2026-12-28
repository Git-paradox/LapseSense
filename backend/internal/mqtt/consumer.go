package mqtt

import (
	"fmt"
	"log"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
)

type Consumer struct {
	client  paho.Client
	tracker *telemetry.SequenceTracker
}

func NewConsumer(brokerURL, clientID, topic string) (*Consumer, error) {
	if brokerURL == "" {
		return nil, fmt.Errorf("MQTT broker URL must not be empty")
	}
	if clientID == "" {
		return nil, fmt.Errorf("MQTT client ID must not be empty")
	}
	if topic == "" {
		return nil, fmt.Errorf("MQTT topic must not be empty")
	}

	consumer := &Consumer{
		tracker: telemetry.NewSequenceTracker(),
	}

	options := paho.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID(clientID).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(2 * time.Second).
		SetOnConnectHandler(func(client paho.Client) {
			log.Printf("connected to MQTT broker %s", brokerURL)
			if token := client.Subscribe(topic, 1, consumer.handleMessage); token.Wait() && token.Error() != nil {
				log.Printf("MQTT subscription failed for %q: %v", topic, token.Error())
				return
			}
			log.Printf("subscribed to MQTT topic %q", topic)
		}).
		SetConnectionLostHandler(func(_ paho.Client, err error) {
			log.Printf("MQTT connection lost: %v", err)
		})

	consumer.client = paho.NewClient(options)
	return consumer, nil
}

func (consumer *Consumer) Connect() error {
	token := consumer.client.Connect()
	token.Wait()
	return token.Error()
}

func (consumer *Consumer) Close() {
	if consumer.client != nil && consumer.client.IsConnected() {
		consumer.client.Disconnect(250)
	}
}

func (consumer *Consumer) handleMessage(_ paho.Client, message paho.Message) {
	event, err := telemetry.Decode(message.Payload())
	if err != nil {
		log.Printf("rejected invalid telemetry topic=%q error=%v", message.Topic(), err)
		return
	}

	status := consumer.tracker.Observe(event.MachineID, event.Sequence)
	if status == telemetry.SequenceGap {
		log.Printf(
			"sequence gap machine=%s received=%d",
			event.MachineID,
			event.Sequence,
		)
	} else if status == telemetry.SequenceDuplicate || status == telemetry.SequenceOutOfOrder {
		log.Printf(
			"sequence anomaly machine=%s received=%d status=%s",
			event.MachineID,
			event.Sequence,
			status,
		)
	}

	log.Printf(
		"telemetry accepted machine=%s sequence=%d state=%s temperature_c=%.2f vibration_mm_s=%.3f rpm=%.2f load_percent=%.2f fault=%v",
		event.MachineID,
		event.Sequence,
		event.OperatingState,
		event.Sensors.TemperatureC,
		event.Sensors.VibrationMMS,
		event.Sensors.RPM,
		event.Sensors.LoadPercent,
		event.Fault,
	)
}
