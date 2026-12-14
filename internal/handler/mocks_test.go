package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"time"

	"github.com/GunarsK-portfolio/messaging-service/internal/email"
	"github.com/GunarsK-portfolio/messaging-service/internal/repository"
	"github.com/GunarsK-portfolio/portfolio-common/models"
	"github.com/GunarsK-portfolio/portfolio-common/queue"
)

// =============================================================================
// Mock Repository
// =============================================================================

type mockRepository struct {
	getEmailByIDFunc          func(ctx context.Context, id int64) (*models.Email, error)
	updateEmailStatusFunc     func(ctx context.Context, id int64, status string, lastError *string) error
	getActiveRecipientsFunc   func(ctx context.Context) ([]models.Recipient, error)
	createDeliveryAttemptFunc func(ctx context.Context, attempt *models.DeliveryAttempt) error
}

func (m *mockRepository) GetEmailByID(ctx context.Context, id int64) (*models.Email, error) {
	if m.getEmailByIDFunc != nil {
		return m.getEmailByIDFunc(ctx, id)
	}
	return nil, nil
}

func (m *mockRepository) UpdateEmailStatus(ctx context.Context, id int64, status string, lastError *string) error {
	if m.updateEmailStatusFunc != nil {
		return m.updateEmailStatusFunc(ctx, id, status, lastError)
	}
	return nil
}

func (m *mockRepository) GetActiveRecipients(ctx context.Context) ([]models.Recipient, error) {
	if m.getActiveRecipientsFunc != nil {
		return m.getActiveRecipientsFunc(ctx)
	}
	return nil, nil
}

func (m *mockRepository) CreateDeliveryAttempt(ctx context.Context, attempt *models.DeliveryAttempt) error {
	if m.createDeliveryAttemptFunc != nil {
		return m.createDeliveryAttemptFunc(ctx, attempt)
	}
	return nil
}

// Verify mock implements Repository interface
var _ repository.Repository = (*mockRepository)(nil)

// =============================================================================
// Mock Email Client
// =============================================================================

type mockEmailClient struct {
	sendEmailFunc func(ctx context.Context, to, subject, body string) error
}

func (m *mockEmailClient) SendEmail(ctx context.Context, to, subject, body string) error {
	if m.sendEmailFunc != nil {
		return m.sendEmailFunc(ctx, to, subject, body)
	}
	return nil
}

// Verify mock implements Client interface
var _ email.Client = (*mockEmailClient)(nil)

// =============================================================================
// Test Helpers
// =============================================================================

// Handler settings the tests share, as the local .env.example sets them.
const (
	testMaxRetries        = 5
	testSendTimeout       = 30 * time.Second
	testVisibilityTimeout = 90 * time.Second
)

func createTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

// newTestHandler builds a Handler with the settings the tests share.
func newTestHandler(repo repository.Repository, emailClient email.Client) *Handler {
	return New(repo, emailClient, createTestLogger(), 5, testMaxRetries, testSendTimeout, testVisibilityTimeout)
}

// deliveryFor builds the queue delivery of an EmailEvent for the email row id.
func deliveryFor(id int64) queue.Delivery {
	body, _ := json.Marshal(models.EmailEvent{EmailID: id})
	return queue.Delivery{Body: body}
}

func strPtr(s string) *string {
	return &s
}

func createTestContactFormEmail() *models.Email {
	return &models.Email{
		ID:          1,
		Type:        models.EmailTypeContactForm,
		Name:        strPtr("John Doe"),
		SenderEmail: strPtr("john@example.com"),
		Subject:     "Test Subject",
		Message:     "Test message content",
		Status:      models.EmailStatusPending,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
}

func createTestDirectEmail() *models.Email {
	return &models.Email{
		ID:             2,
		Type:           models.EmailTypeEmailVerification,
		RecipientEmail: strPtr("user@example.com"),
		Subject:        "Verify your email address",
		Message:        "<html><body><p>Click here to verify</p></body></html>",
		Status:         models.EmailStatusPending,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
}

func createTestRecipient() models.Recipient {
	return models.Recipient{
		ID:        1,
		Email:     "admin@example.com",
		Name:      "Admin User",
		IsActive:  true,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

func createTestRecipients() []models.Recipient {
	return []models.Recipient{
		{
			ID:        1,
			Email:     "admin@example.com",
			Name:      "Admin User",
			IsActive:  true,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		{
			ID:        2,
			Email:     "support@example.com",
			Name:      "Support Team",
			IsActive:  true,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
	}
}

// Context key for propagation tests
type ctxKey struct{}
