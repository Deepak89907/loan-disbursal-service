package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type EnvConfig struct {
	AppPort string
	AppEnv  string

	EnableDatabase         bool
	EnableRedis            bool
	EnableKafka            bool
	EnableBackgroundWorker bool

	DBHost                   string
	DBPort                   string
	DBUser                   string
	DBPassword               string
	DBName                   string
	DBMaxOpenConns           int
	DBMaxIdleConns           int
	DBConnMaxLifetimeMinutes time.Duration

	RedisHost     string
	RedisPort     string
	RedisPassword string
	RedisDB       int

	KafkaBrokers       []string
	KafkaTopicDisburse string
	KafkaConsumerGroup string

	MaxRetryAttempts      int
	RetryBaseDelaySeconds int

	RateLimitRPS int
}

var Env *EnvConfig

func LoadEnv() error {
	_ = godotenv.Load()

	Env = &EnvConfig{
		AppPort: getEnv("APP_PORT", "8080"),
		AppEnv:  getEnv("APP_ENV", "development"),

		EnableDatabase:         getEnvBool("ENABLE_DATABASE", true),
		EnableRedis:            getEnvBool("ENABLE_REDIS", false),
		EnableKafka:            getEnvBool("ENABLE_KAFKA", false),
		EnableBackgroundWorker: getEnvBool("ENABLE_BACKGROUND_WORKER", false),

		DBHost:                   getEnv("DB_HOST", "localhost"),
		DBPort:                   getEnv("DB_PORT", "3306"),
		DBUser:                   getEnv("DB_USER", "root"),
		DBPassword:               getEnv("DB_PASSWORD", "root"),
		DBName:                   getEnv("DB_NAME", "loan_disbursal"),
		DBMaxOpenConns:           getEnvInt("DB_MAX_OPEN_CONNS", 25),
		DBMaxIdleConns:           getEnvInt("DB_MAX_IDLE_CONNS", 10),
		DBConnMaxLifetimeMinutes: time.Duration(getEnvInt("DB_CONN_MAX_LIFETIME_MINUTES", 5)) * time.Minute,

		RedisHost:     getEnv("REDIS_HOST", "localhost"),
		RedisPort:     getEnv("REDIS_PORT", "6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       getEnvInt("REDIS_DB", 0),

		KafkaBrokers:       strings.Split(getEnv("KAFKA_BROKERS", "localhost:9092"), ","),
		KafkaTopicDisburse: getEnv("KAFKA_TOPIC_DISBURSEMENT", "disbursement-events"),
		KafkaConsumerGroup: getEnv("KAFKA_CONSUMER_GROUP", "loan-disbursal-service"),

		MaxRetryAttempts:      getEnvInt("MAX_RETRY_ATTEMPTS", 3),
		RetryBaseDelaySeconds: getEnvInt("RETRY_BASE_DELAY_SECONDS", 5),

		RateLimitRPS: getEnvInt("RATE_LIMIT_RPS", 100),
	}

	return nil
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if val, ok := os.LookupEnv(key); ok {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if val, ok := os.LookupEnv(key); ok {
		b, err := strconv.ParseBool(val)
		if err == nil {
			return b
		}
	}
	return fallback
}
