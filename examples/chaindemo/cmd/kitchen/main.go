// Command kitchen brews the orders it reads from the Pulsar topic
// tea-orders and tells the orders service when each one is ready.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/JustinTurkaly/proofstack/examples/chaindemo"
	"github.com/apache/pulsar-client-go/pulsar"
)

type ticket struct {
	ID   int    `json:"id"`
	Item string `json:"item"`
	Qty  int    `json:"qty"`
}

type kitchen struct {
	ordersURL string
	http      *http.Client
}

func main() {
	client, err := pulsar.NewClient(pulsar.ClientOptions{URL: env("PULSAR_URL", "pulsar://127.0.0.1:6650")})
	if err != nil {
		log.Fatal(err)
	}
	consumer, err := client.Subscribe(pulsar.ConsumerOptions{Topic: "tea-orders", SubscriptionName: "kitchen",
		SubscriptionInitialPosition: pulsar.SubscriptionPositionLatest})
	if err != nil {
		log.Fatal(err)
	}
	k := &kitchen{ordersURL: env("ORDERS_URL", "http://127.0.0.1:8097"), http: &http.Client{}}
	go func() {
		http.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
		log.Fatal(http.ListenAndServe(env("ADDR", "127.0.0.1:8099"), nil))
	}()
	log.Print("kitchen is reading tea-orders")
	for {
		msg, err := consumer.Receive(context.Background())
		if err != nil {
			log.Fatal(err)
		}
		if err := k.handle(msg); err != nil {
			log.Print(err)
			consumer.Nack(msg)
			continue
		}
		_ = consumer.Ack(msg)
	}
}

// handle brews one order from the topic and calls the orders service back.
func (k *kitchen) handle(msg pulsar.Message) error {
	var t ticket
	if err := json.Unmarshal(msg.Payload(), &t); err != nil {
		return fmt.Errorf("bad ticket: %w", err)
	}
	steep := steepSeconds(t.Item, t.Qty)
	traceparent := chaindemo.Traceparent(msg.Properties()["traceparent"])
	body, _ := json.Marshal(map[string]int{"steep_seconds": steep})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/orders/%d/ready", k.ordersURL, t.ID), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("traceparent", traceparent)
	res, err := k.http.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("orders said %d for order %d", res.StatusCode, t.ID)
	}
	return nil
}

// steepSeconds is how long the pot steeps: green tea is quick, a big pot
// takes longer.
func steepSeconds(item string, qty int) int {
	base := 240
	if item == "green tea" {
		base = 120
	}
	if qty > 2 {
		base += 30 * (qty - 2)
	}
	return base
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}
