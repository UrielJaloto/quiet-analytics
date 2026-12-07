package kafka

import (
	"context"
	"fmt"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	replicationFactor     = 1
	retentionMilliseconds = "604800000"
)

type TopicCreator struct {
	brokers    []string
	topic      string
	partitions int32
}

func NewTopicCreator(brokers []string, topic string, partitions int32) *TopicCreator {
	return &TopicCreator{brokers: brokers, topic: topic, partitions: partitions}
}

func (c *TopicCreator) CreateTopic(ctx context.Context) (bool, error) {
	client, err := kgo.NewClient(kgo.SeedBrokers(c.brokers...))
	if err != nil {
		return false, fmt.Errorf("create topic: %w", err)
	}
	defer client.Close()
	admin := kadm.NewClient(client)
	existing, err := admin.ListTopics(ctx, c.topic)
	if err != nil {
		return false, fmt.Errorf("list topics: %w", err)
	}
	if existing.Has(c.topic) && existing[c.topic].Err == nil {
		return false, nil
	}
	configs := map[string]*string{"retention.ms": new(retentionMilliseconds)}
	created, err := admin.CreateTopic(ctx, c.partitions, replicationFactor, configs, c.topic)
	if err == nil {
		err = created.Err
	}
	if err != nil {
		return false, fmt.Errorf("create topic: %w", err)
	}
	return true, nil
}
