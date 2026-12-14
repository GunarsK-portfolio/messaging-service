package config

import (
	"fmt"
	"strconv"
	"time"

	common "github.com/GunarsK-portfolio/portfolio-common/config"
)

// Config holds all configuration for the messaging worker service
type Config struct {
	common.DatabaseConfig
	common.SQSConfig
	SES                 SESConfig
	HealthPort          int
	MaxConcurrentEmails int
	SendTimeout         time.Duration
}

// Load loads all configuration from environment variables
func Load() *Config {
	healthPortStr := common.GetEnv("PORT", "8080")
	healthPort, err := strconv.Atoi(healthPortStr)
	if err != nil {
		panic(fmt.Sprintf("Invalid PORT: %v", err))
	}

	cfg := &Config{
		DatabaseConfig:      common.NewDatabaseConfig(),
		SQSConfig:           common.NewSQSConfig(),
		SES:                 NewSESConfig(),
		HealthPort:          healthPort,
		MaxConcurrentEmails: common.GetEnvInt("MAX_CONCURRENT_EMAILS", 5),
		SendTimeout:         common.GetEnvDuration("EMAIL_SEND_TIMEOUT", 30*time.Second),
	}

	if cfg.SendTimeout < time.Second {
		panic(fmt.Sprintf("EMAIL_SEND_TIMEOUT (%s) must be at least 1s", cfg.SendTimeout))
	}
	// The send window is visibility minus one send timeout, so this leaves room for at least one full send.
	if cfg.VisibilityTimeout < 2*cfg.SendTimeout {
		panic(fmt.Sprintf("SQS_VISIBILITY_TIMEOUT (%s) must be at least twice EMAIL_SEND_TIMEOUT (%s)",
			cfg.VisibilityTimeout, cfg.SendTimeout))
	}

	return cfg
}
