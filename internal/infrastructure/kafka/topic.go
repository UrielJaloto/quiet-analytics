package kafka

import (
	"context"
	"fmt"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	replicationFactor = 1
	retentionMilliseconds   = "604800000"
)

func EnsureTopic(ctx context.Context, brokers []string, topic string, partitions int32) (bool, error) {
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return false, fmt.Errorf("create topic: %w", err)
	}
	defer client.Close()
	admin := kadm.NewClient(client)
	existing, err := admin.ListTopics(ctx, topic)
	if err != nil {
		return false, fmt.Errorf("list topics: %w", err)
	}
	if existing.Has(topic) && existing[topic].Err == nil {
		return false, nil
	}
	configs := map[string]*string{"retention.ms": new(retentionMilliseconds)}
	created, err := admin.CreateTopic(ctx, partitions, replicationFactor, configs, topic)
	if err == nil {
		err = created.Err
	}
	if err != nil {
		return false, fmt.Errorf("create topic: %w", err)
	}
	return true, nil
}
