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

	created, err := EnsureTopic(ctx, testBrokers(), topic, 3)
	if !created || err != nil {
		t.Fatalf("first EnsureTopic = %v, %v; want true, nil", created, err)
	}
	created, err = EnsureTopic(ctx, testBrokers(), topic, 3)
	if created || err != nil {
		t.Fatalf("second EnsureTopic = %v, %v; want false, nil", created, err)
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

	_, err := EnsureTopic(ctx, []string{"127.0.0.1:1"}, uniqueName(t), 1)

	if err == nil || !strings.HasPrefix(err.Error(), "list topics: ") {
		t.Errorf("EnsureTopic = %v, want a list topics error", err)
	}
}

func TestCreateTopic_BadBroker_ReturnsErr(t *testing.T) {
	_, err := EnsureTopic(context.Background(), []string{"localhost:notaport"}, uniqueName(t), 1)

	if err == nil || !strings.HasPrefix(err.Error(), "create topic: ") {
		t.Errorf("EnsureTopic = %v, want a create topic error", err)
	}
}

func TestCreateTopic_InvalidPartitions_ReturnsErr(t *testing.T) {
	topic := uniqueName(t)

	_, err := EnsureTopic(context.Background(), testBrokers(), topic, -5)

	if err == nil || !strings.HasPrefix(err.Error(), "create topic: ") {
		t.Errorf("EnsureTopic = %v, want a create topic error", err)
	}
}
