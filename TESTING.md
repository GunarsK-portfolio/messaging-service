# Testing Guide

## Overview

The messaging-service uses Go's standard `testing` package for unit tests.
This is a background worker service that consumes email events from SQS and
sends the emails via AWS SES.

Current coverage: 99.0% on handler

## Quick Commands

```bash
# Run all tests
go test ./...

# Run with coverage
go test -cover ./...

# Run handler tests only
go test -v ./internal/handler/

# Generate coverage report
go test -coverprofile=coverage.out ./internal/handler/
go tool cover -html=coverage.out -o coverage.html

# Run specific test
go test -v -run TestProcess_ContactFormSuccess ./internal/handler/

# Run the retry budget table
go test -v -run TestProcess_RetryBudget ./internal/handler/
```

## Test Files

**`internal/handler/`** - 26 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Constructor | 2 | Handler initialization, concurrency default |
| Process Success | 4 | Contact form, single recipient, direct email, skip already sent |
| Process Errors | 8 | Invalid JSON, not found, no recipients, failures |
| Retry Budget | 3 | Attempt 5 retries, attempt 6 permanent, unmarked row, shutdown |
| Deadlines | 3 | Send timeout and window, outcome written after the deadline, one write deadline |
| Delivery Attempts | 3 | Success/failure recording, continue on record error |
| Email Content | 1 | Subject and body formatting |
| Context | 1 | Context propagation to repository |
| Helpers | 1 | formatContactFormBody field coverage |

Tests are organized in: `handler_test.go`, `mocks_test.go`.

## Key Testing Patterns

**Mock Repository**: Function fields allow per-test behavior customization

```go
mockRepo := &mockRepository{
    getEmailByIDFunc: func(
        ctx context.Context, id int64,
    ) (*models.Email, error) {
        return createTestContactFormEmail(), nil
    },
    getActiveRecipientsFunc: func(
        ctx context.Context,
    ) ([]models.Recipient, error) {
        return createTestRecipients(), nil
    },
}
```

**Mock Email Client**: Simulates SES behavior

```go
mockEmail := &mockEmailClient{
    sendEmailFunc: func(
        ctx context.Context, to, subject, body string,
    ) error {
        return nil // success
    },
}
```

**Queue Delivery**: `deliveryFor` builds a `queue.Delivery` for an `EmailEvent`

```go
err := handler.Process(context.Background(), deliveryFor(1))
```

**Test Helpers**: Factory functions for consistent test data

```go
email := createTestContactFormEmail()
recipient := createTestRecipient()
recipients := createTestRecipients()
```

## Test Categories

### Success Cases

- Contact form to multiple recipients
- Contact form to a single recipient
- Direct email to its `recipient_email`
- Skip processing for already-sent messages

### Error Cases

- Invalid JSON in delivery body
- Message not found in database
- No active recipients configured
- Direct email without `recipient_email`
- Direct email send failure
- Database error fetching recipients
- All email deliveries fail
- Partial failure (some emails succeed) still marks as sent

### Retry Budget and Deadlines

- Marked failures retry on the ladder until attempt 6 goes to the DLQ
- A failed status write or a shutdown spends no attempt
- Each send is bounded by the send timeout and the visibility window
- The outcome is still written after the deadline lapses
- Every outcome write of a message shares one deadline after the sends

### Edge Cases

- Delivery attempt recording failure doesn't fail overall process
- Context propagation through all layers
- Email body contains all required fields

## Service Characteristics

The messaging-service is a worker (not HTTP API):

- **Input**: `queue.Delivery` from SQS
- **Processing**: Fetch message → Get recipients → Send emails → Record attempts
- **Output**: Message status update (sent/failed)

### Message Flow

1. Receive `EmailEvent` from the queue
2. Fetch message details from PostgreSQL
3. Check if already sent (idempotency)
4. Get active recipients (contact form) or use `recipient_email`
5. Send email to each recipient via SES
6. Record delivery attempt for each
7. Update message status based on results

### Retry Behavior

- At least one successful email = message marked "sent"
- All emails fail = message marked "failed" with error
- A failure that marks the row is attempt `attempts + 1`: attempts 1-5 retry
  on the ladder, attempt 6 goes to the DLQ, whatever the receive count
- A failure before the row is marked carries no attempt
- Recording delivery attempts can fail without failing the overall process

## Contributing Tests

1. Follow naming: `Test<FunctionName>_<Scenario>`
2. Use section markers for organization
3. Mock only the repository/email methods needed for each test
4. Verify coverage: `go test -cover ./internal/handler/`
5. Run CI: `task ci:all`
