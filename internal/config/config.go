package config

import (
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Kafka    KafkaConfig
	Gateway  GatewayConfig
	Users    UsersConfig
}

type ServerConfig struct {
	Port string
}

type DatabaseConfig struct {
	URL string
}

type RedisConfig struct {
	Addr     string
	Password string
}

type KafkaConfig struct {
	Brokers []string
}

// GatewayConfig points at api-gateway's internal WebSocket delivery endpoint.
type GatewayConfig struct {
	InternalURL    string
	InternalSecret string
}

type UsersConfig struct {
	ServiceURL string
}

func Load() (*Config, error) {
	viper.SetDefault("SERVER_PORT", "8087")
	viper.SetDefault("REDIS_ADDR", "localhost:6379")
	viper.SetDefault("KAFKA_BROKERS", "localhost:29092")
	viper.SetDefault("API_GATEWAY_INTERNAL_URL", "http://localhost:8080")
	viper.SetDefault("USER_SERVICE_URL", "http://localhost:8081")

	viper.AutomaticEnv()

	cfg := &Config{
		Server: ServerConfig{
			Port: viper.GetString("SERVER_PORT"),
		},
		Database: DatabaseConfig{
			URL: viper.GetString("DATABASE_URL"),
		},
		Redis: RedisConfig{
			Addr:     viper.GetString("REDIS_ADDR"),
			Password: viper.GetString("REDIS_PASSWORD"),
		},
		Kafka: KafkaConfig{
			Brokers: strings.Split(viper.GetString("KAFKA_BROKERS"), ","),
		},
		Gateway: GatewayConfig{
			InternalURL:    viper.GetString("API_GATEWAY_INTERNAL_URL"),
			InternalSecret: viper.GetString("INTERNAL_SECRET"),
		},
		Users: UsersConfig{
			ServiceURL: viper.GetString("USER_SERVICE_URL"),
		},
	}

	if cfg.Database.URL == "" {
		cfg.Database.URL = "postgres://snaply:snaply_secret@localhost:5432/messages?sslmode=disable"
	}
	if cfg.Gateway.InternalSecret == "" {
		cfg.Gateway.InternalSecret = "dev_internal_secret_change_in_production"
	}

	return cfg, nil
}
