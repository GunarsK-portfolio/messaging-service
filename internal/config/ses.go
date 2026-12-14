package config

import (
	"fmt"

	"github.com/go-playground/validator/v10"

	common "github.com/GunarsK-portfolio/portfolio-common/config"
)

// SESConfig holds AWS SES email configuration.
//
// Credential handling:
//   - LocalStack (development): Set SES_ENDPOINT and provide AWS_ACCESS_KEY_ID/AWS_SECRET_ACCESS_KEY
//   - AWS (production): Leave credentials empty to use IAM role-based authentication
//     (EC2 instance profile, ECS task role, or IRSA for EKS)
//
// Never commit real AWS credentials. Use environment variables or secrets manager.
type SESConfig struct {
	Region      string `validate:"required"`
	Endpoint    string // Optional: LocalStack endpoint (e.g., http://localhost:4566) for local dev
	AccessKey   string // Optional: AWS_ACCESS_KEY_ID - required for LocalStack, omit for IAM roles
	SecretKey   string // Optional: AWS_SECRET_ACCESS_KEY - required for LocalStack, omit for IAM roles
	SenderEmail string `validate:"required,email"`
}

// NewSESConfig loads SESConfig from environment variables, panicking when invalid.
func NewSESConfig() SESConfig {
	cfg := SESConfig{
		Region:      common.GetEnvRequired("AWS_REGION"),
		Endpoint:    common.GetEnv("SES_ENDPOINT", ""),
		AccessKey:   common.GetEnv("AWS_ACCESS_KEY_ID", ""),
		SecretKey:   common.GetEnv("AWS_SECRET_ACCESS_KEY", ""),
		SenderEmail: common.GetEnvRequired("SES_SENDER_EMAIL"),
	}

	if err := validator.New().Struct(cfg); err != nil {
		panic(fmt.Sprintf("Invalid SES configuration: %v", err))
	}

	hasAccessKey := cfg.AccessKey != ""
	if hasAccessKey != (cfg.SecretKey != "") {
		panic("AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY must both be provided or both be empty")
	}
	if cfg.Endpoint != "" && !hasAccessKey {
		panic("AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are required when using SES_ENDPOINT (LocalStack)")
	}

	return cfg
}
