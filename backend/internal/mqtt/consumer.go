package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
)

const DefaultTopic = "lapsesense/v1/machines/+/telemetry"

type telemetryStore interface {
	Save(context.Context, telemetry.Event) (bool, error)
}

type Consumer struct {
	client    paho.Client
	onPersist func(string, []byte)
}

func NewConsumer(brokerURL, clientID, topic string, store telemetryStore, callbacks ...func(string, []byte)) (*Consumer, error) {
	if brokerURL == "" {
		return nil, fmt.Errorf("MQTT broker URL must not be empty")
	}
	if clientID == "" {
		return nil, fmt.Errorf("MQTT client ID must not be empty")
	}
	if topic == "" {
		return nil, fmt.Errorf("MQTT topic must not be empty")
	}
	if store == nil {
		return nil, fmt.Errorf("telemetry store must not be nil")
	}

	consumer := &Consumer{}
	if len(callbacks) > 0 {
		consumer.onPersist = callbacks[0]
	}
	options := paho.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID(clientID).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(2 * time.Second).
		SetAutoAckDisabled(true).
		SetOnConnectHandler(func(client paho.Client) {
			log.Printf("connected to MQTT broker %s", brokerURL)
			token := client.Subscribe(topic, 1, consumer.handleMessage(store))
			token.Wait()
			if token.Error() != nil {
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

func (consumer *Consumer) handleMessage(store telemetryStore) paho.MessageHandler {
	return func(_ paho.Client, message paho.Message) {
		event, err := telemetry.Decode(message.Payload())
		if err != nil {
			log.Printf("rejected invalid telemetry topic=%q error=%v", message.Topic(), err)
			message.Ack()
			return
		}
		if err := telemetry.ValidateTopic(message.Topic(), event); err != nil {
			log.Printf("rejected telemetry with topic mismatch topic=%q error=%v", message.Topic(), err)
			message.Ack()
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ctx, endSpan := startTelemetrySpan(ctx, message.Topic(), event.MachineID, event.RunID)
		defer func() { endSpan(err) }()

		inserted, err := store.Save(ctx, event)
		if err != nil {
			log.Printf("telemetry persistence failed event_id=%s machine=%s error=%v; leaving MQTT message unacknowledged",
				event.EventID, event.MachineID, err)
			return
		}
		if !inserted {
			log.Printf("duplicate telemetry ignored event_id=%s machine=%s", event.EventID, event.MachineID)
		} else {
			log.Printf("telemetry persisted event_id=%s machine=%s run=%s sequence=%d",
				event.EventID, event.MachineID, event.RunID, event.Sequence)
			if consumer.onPersist != nil {
				if payload, marshalErr := json.Marshal(event); marshalErr == nil {
					consumer.onPersist(event.MachineID, payload)
				}
			}
		}
		message.Ack()
	}
}
