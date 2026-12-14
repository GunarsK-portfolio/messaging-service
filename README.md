# Messaging Service

![CI](https://github.com/GunarsK-portfolio/messaging-service/workflows/CI/badge.svg)
[![Go Report Card](https://goreportcard.com/badge/github.com/GunarsK-portfolio/messaging-service)](https://goreportcard.com/report/github.com/GunarsK-portfolio/messaging-service)
[![codecov](https://codecov.io/gh/GunarsK-portfolio/messaging-service/graph/badge.svg)](https://codecov.io/gh/GunarsK-portfolio/messaging-service)
[![CodeRabbit](https://img.shields.io/coderabbit/prs/github/GunarsK-portfolio/messaging-service?label=CodeRabbit&color=2ea44f)](https://coderabbit.ai)

Background worker that consumes email events from SQS and sends the emails
via AWS SES.

## Features

- Consumes `EmailEvent` from the `emails` queue
- Fetches message details and active recipients from PostgreSQL
- Sends emails via SES (LocalStack locally, AWS SES in production)
- Tracks delivery attempts for idempotency
- Retry ladder applied as a per-failure visibility timeout (1m, 5m, 30m, 2h, 11h)
- Graceful shutdown handling

## Tech Stack

- **Language**: Go 1.27.5
- **Queue**: AWS SQS (LocalStack for local dev)
- **Database**: PostgreSQL (GORM)
- **Email**: AWS SES (LocalStack for local dev)

## Prerequisites

- Go 1.27.5+
- Node.js 22+ and npm 11.10+
- PostgreSQL (or use Docker Compose)
- LocalStack (for local SES and SQS)

## Project Structure

```text
messaging-service/
├── cmd/
│   └── worker/           # Worker entrypoint
└── internal/
    ├── config/           # Configuration
    ├── email/            # SES email client
    ├── handler/          # Message handler
    ├── repository/       # Data access layer
    └── routes/           # Health routes
```

## Quick Start

### Using Docker Compose

```bash
# From infrastructure directory
docker compose up -d messaging-service
```

### Local Development

1. Create `.env` from `.env.example` with the shared credentials:

```bash
# From infrastructure directory
task env:sync
```

1. Start infrastructure (if not running):

```bash
# From infrastructure directory
docker compose up -d postgres localstack flyway
```

1. Run the worker:

```bash
go run cmd/worker/main.go
```

## Available Commands

Using Task:

```bash
# Development
task run                 # Run the worker locally
task dev:install-tools   # Install dev tools

# Build and test
task build               # Build binary
task test                # Run tests
task test:coverage       # Run tests with coverage report
task clean               # Clean build artifacts

# Code quality
task format              # Format code with golangci-lint fmt
task tidy                # Tidy go.mod
task verify              # Verify downloaded dependencies
task lint                # Run golangci-lint
task vet                 # Run go vet

# Security
task security:scan       # Run gosec security scanner
task security:vuln       # Check for vulnerabilities

# Docker
task docker:build        # Build Docker image
task docker:run          # Run service with Docker Compose
task docker:stop         # Stop the Docker Compose stack
task docker:logs         # View container logs

# CI/CD
task ci:all              # Install tools, format, tidy, vet, then ci:checks
task ci:checks           # Run the CI checks in parallel
task ci:fix              # Auto-fix formatting, go.mod and Markdown
```

Using Go directly:

```bash
go run cmd/worker/main.go                    # Run
go build -o bin/messaging-service cmd/worker/main.go  # Build
go test ./...                                 # Test
```

## Environment Variables

See [.env.example](.env.example) for all available configuration options.

### AWS Credentials

- **Local development**: Set `SES_ENDPOINT` and `SQS_ENDPOINT` to the LocalStack
  URL and provide `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY` (any value works
  with LocalStack)
- **Production**: Leave `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` empty.
  The SDK will automatically use IAM role credentials (EC2 instance profile,
  ECS task role, or IRSA for EKS)

## Message Flow

1. `auth-service` and `messaging-api` publish an `EmailEvent` to SQS
2. Worker consumes the event from the `emails` queue
3. Loads the email row from PostgreSQL
4. Sends a contact form to every active recipient, any other email to its
   `recipient_email`, via SES
5. Records each delivery attempt
6. Updates the email status (sent/failed)

On failure the message is hidden for the next `SQS_RETRY_DELAYS` step, indexed
by the email row's `attempts` rather than the SQS receive count. Once the row
has failed one time more than the ladder has steps, the message moves to the
dead-letter queue for manual inspection. Permanent failures (e.g. malformed
message payloads) skip the ladder and go straight to the dead-letter queue.

Each SES send is bounded by `EMAIL_SEND_TIMEOUT`, and all sends of one message
end `EMAIL_SEND_TIMEOUT` before `SQS_VISIBILITY_TIMEOUT` runs out, so the
status writes land before the message turns visible again. The worker refuses
to start unless `SQS_VISIBILITY_TIMEOUT` is at least twice `EMAIL_SEND_TIMEOUT`.

`/health` reports PostgreSQL and the consumer; `/livez` answers without
touching either.

## Integration

This service works with:

- **auth-service** and **messaging-api**: Publish `EmailEvent`s
- **PostgreSQL**: Stores messages, recipients, and delivery attempts
- **SQS**: Message queue with a per-failure retry ladder and DLQ
- **AWS SES**: Email delivery (LocalStack for local development)

## License

[MIT](LICENSE)
