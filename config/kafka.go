package config

import (
	"fmt"

	"github.com/IBM/sarama"
)

var KafkaProducer sarama.SyncProducer

func InitKafka() error {
	cfg := sarama.NewConfig()
	cfg.Producer.RequiredAcks = sarama.WaitForAll
	cfg.Producer.Retry.Max = 3
	cfg.Producer.Return.Successes = true

	producer, err := sarama.NewSyncProducer(Env.KafkaBrokers, cfg)
	if err != nil {
		return fmt.Errorf("failed to create kafka producer: %w", err)
	}

	KafkaProducer = producer
	return nil
}
