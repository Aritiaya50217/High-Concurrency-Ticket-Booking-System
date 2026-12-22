package kafka

import (
	"context"
	"errors"
	"io"
	"log"

	"github.com/segmentio/kafka-go"
)

type Consumer struct {
	reader *kafka.Reader
}

func NewConsumer(brokers []string, topic, groupID string) *Consumer {
	return &Consumer{reader: kafka.NewReader(kafka.ReaderConfig{
		Brokers: brokers,
		Topic:   topic,
		GroupID: groupID,
	})}
}

func (c *Consumer) Start(ctx context.Context, handler func([]byte) error) {
	for {
		msg, err := c.reader.ReadMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
				log.Println("kafka consumer stopped")
				return
			}
			log.Println("kafka error : ", err)
			continue
		}

		if err := handler(msg.Value); err != nil {
			log.Println("kafka message handler error : ", err)
			continue
		}

		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			log.Println("kafka commit error: ", err)
			continue
		}
	}
}

func (c *Consumer) Close() error {
	return c.reader.Close()
}
