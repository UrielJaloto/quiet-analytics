//go:build integration

package kafka

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCreateTopic_CreatesOnce(t *testing.T) {
	topic := uniqueName(t)
	ctx := context.Background()
	admin := adminClient(t)
	t.Cleanup(func() { admin.DeleteTopics(context.Background(), topic) })

	created, err := NewTopicCreator(testBrokers(), topic, 3).CreateTopic(ctx)
	if !created || err != nil {
		t.Fatalf("first CreateTopic = %v, %v; want true, nil", created, err)
	}
	created, err = NewTopicCreator(testBrokers(), topic, 3).CreateTopic(ctx)
	if created || err != nil {
		t.Fatalf("second CreateTopic = %v, %v; want false, nil", created, err)
	}

	details, err := admin.ListTopics(ctx, topic)
	if err != nil || len(details[topic].Partitions) != 3 {
		t.Errorf("partitions = %d, %v; want 3", len(details[topic].Partitions), err)
	}
	configs, err := admin.DescribeTopicConfigs(ctx, topic)
	retention, _ := configs.On(topic, nil)
	value := ""
	for _, config := range retention.Configs {
		if config.Key == "retention.ms" && config.Value != nil {
			value = *config.Value
		}
	}
	if err != nil || value != "604800000" {
		t.Errorf("retention.ms = %q, %v; want 604800000", value, err)
	}
}

func TestCreateTopic_Unreachable_ReturnsErr(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := NewTopicCreator([]string{"127.0.0.1:1"}, uniqueName(t), 1).CreateTopic(ctx)

	if err == nil || !strings.HasPrefix(err.Error(), "list topics: ") {
		t.Errorf("CreateTopic = %v, want a list topics error", err)
	}
}

func TestCreateTopic_BadBroker_ReturnsErr(t *testing.T) {
	_, err := NewTopicCreator([]string{"localhost:notaport"}, uniqueName(t), 1).CreateTopic(context.Background())

	if err == nil || !strings.HasPrefix(err.Error(), "create topic: ") {
		t.Errorf("CreateTopic = %v, want a create topic error", err)
	}
}

func TestCreateTopic_InvalidPartitions_ReturnsErr(t *testing.T) {
	topic := uniqueName(t)

	_, err := NewTopicCreator(testBrokers(), topic, -5).CreateTopic(context.Background())

	if err == nil || !strings.HasPrefix(err.Error(), "create topic: ") {
		t.Errorf("CreateTopic = %v, want a create topic error", err)
	}
}
