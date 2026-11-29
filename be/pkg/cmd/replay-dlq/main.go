// replay-dlq moves every message from <queue>.dlq back to <queue> with the retry counter reset.
//
//	go run ./pkg/cmd/replay-dlq -queue notification.order_paid
package main

import (
	"context"
	"flag"
	"os"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"tiketku/pkg/broker"
	"tiketku/pkg/logger"
)

func main() {
	queue := flag.String("queue", "", "source queue name (without .dlq)")
	url := flag.String("amqp", envOr("AMQP_URL", "amqp://tiketku:tiketku@localhost:5672/"), "AMQP URL")
	flag.Parse()
	log := logger.New("replay-dlq")
	if *queue == "" {
		log.Error("missing -queue")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	conn, err := broker.Dial(ctx, *url, log)
	if err != nil {
		log.Error("connect", "err", err)
		os.Exit(1)
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		log.Error("channel", "err", err)
		os.Exit(1)
	}
	defer ch.Close()
	pub := broker.NewPublisher(conn)

	n := 0
	for {
		d, ok, err := ch.Get(broker.DLQName(*queue), false)
		if err != nil {
			log.Error("get", "err", err)
			os.Exit(1)
		}
		if !ok {
			break
		}
		headers := amqp.Table{}
		for k, v := range d.Headers {
			if k != broker.HeaderRetryCount && k != broker.HeaderLastError {
				headers[k] = v
			}
		}
		msg := amqp.Publishing{Headers: headers, ContentType: d.ContentType, MessageId: d.MessageId,
			CorrelationId: d.CorrelationId, Type: d.Type, Timestamp: d.Timestamp, Body: d.Body}
		if err := pub.PublishRaw(ctx, "", *queue, msg); err != nil {
			_ = d.Nack(false, true)
			log.Error("republish", "err", err)
			os.Exit(1)
		}
		_ = d.Ack(false)
		n++
	}
	log.Info("replayed", "queue", *queue, "messages", n)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
