package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/GunarsK-portfolio/portfolio-common/logger"
	"github.com/GunarsK-portfolio/portfolio-common/models"
	"github.com/GunarsK-portfolio/portfolio-common/queue"

	"github.com/GunarsK-portfolio/messaging-service/internal/email"
	"github.com/GunarsK-portfolio/messaging-service/internal/repository"
)

// defaultMaxConcurrentEmails is used when no positive limit is provided
const defaultMaxConcurrentEmails = 5

// Handler processes email events from the queue
type Handler struct {
	repo                repository.Repository
	emailClient         email.Client
	logger              *slog.Logger
	maxConcurrentEmails int
	maxRetries          int
	sendTimeout         time.Duration
	sendWindow          time.Duration
}

// New creates a message handler; maxConcurrentEmails <= 0 falls back to defaultMaxConcurrentEmails.
func New(
	repo repository.Repository,
	emailClient email.Client,
	logger *slog.Logger,
	maxConcurrentEmails, maxRetries int,
	sendTimeout, visibilityTimeout time.Duration,
) *Handler {
	if maxConcurrentEmails <= 0 {
		maxConcurrentEmails = defaultMaxConcurrentEmails
	}
	return &Handler{
		repo:                repo,
		emailClient:         emailClient,
		logger:              logger,
		maxConcurrentEmails: maxConcurrentEmails,
		maxRetries:          maxRetries,
		sendTimeout:         sendTimeout,
		sendWindow:          visibilityTimeout - sendTimeout,
	}
}

// Process handles a single email delivery from the queue
func (h *Handler) Process(ctx context.Context, delivery queue.Delivery) error {
	log := logger.FromContext(ctx, h.logger)

	var event models.EmailEvent
	if err := json.Unmarshal(delivery.Body, &event); err != nil {
		log.Error("Failed to unmarshal event", "error", err, "bodyLength", len(delivery.Body))
		// A malformed payload can never succeed - skip the retry ladder.
		return queue.Permanent(fmt.Errorf("unmarshal event: %w", err))
	}

	log = log.With("emailId", event.EmailID)
	log.Info("Processing email")

	// The sends end one send timeout before the message turns visible again, leaving that for the status writes and the settle.
	ctx, cancel := context.WithTimeout(ctx, h.sendWindow)
	defer cancel()

	msg, err := h.repo.GetEmailByID(ctx, event.EmailID)
	if err != nil {
		log.Error("Failed to get email", "error", err)
		// The row is not marked, so no attempt is spent and the consumer backs off by receive count.
		return fmt.Errorf("get email %d: %w", event.EmailID, err)
	}

	if msg.Status == models.EmailStatusSent {
		log.Info("Email already sent, skipping")
		return nil
	}

	// Route based on email type
	if msg.Type == models.EmailTypeContactForm {
		return h.processContactForm(ctx, log, msg)
	}
	return h.processDirectEmail(ctx, log, msg)
}

// processContactForm sends to all active recipients from the recipients table
func (h *Handler) processContactForm(ctx context.Context, log *slog.Logger, msg *models.Email) error {
	recipients, err := h.repo.GetActiveRecipients(ctx)
	if err != nil {
		log.Error("Failed to get recipients", "error", err)
		return fmt.Errorf("get recipients: %w", err)
	}

	if len(recipients) == 0 {
		log.Warn("No active recipients configured")
		return h.fail(ctx, log, msg, errors.New("no active recipients configured"))
	}

	subject := fmt.Sprintf("Contact Form: %s", msg.Subject)
	body := h.formatContactFormBody(msg)

	type result struct {
		recipient string
		err       error
	}

	var (
		wg          sync.WaitGroup
		resultsChan = make(chan result, len(recipients))
		semaphore   = make(chan struct{}, h.maxConcurrentEmails)
	)

	for _, recipient := range recipients {
		wg.Add(1)
		go func(r models.Recipient) {
			defer wg.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			sendErr := h.sendAndRecord(ctx, log, msg, r.Email, subject, body)
			resultsChan <- result{recipient: r.Email, err: sendErr}
		}(recipient)
	}

	wg.Wait()
	close(resultsChan)

	var lastErr error
	successCount := 0

	for res := range resultsChan {
		if res.err != nil {
			lastErr = res.err
			log.Error("Failed to send to recipient", "recipient", res.recipient, "error", res.err)
		} else {
			successCount++
		}
	}

	if successCount > 0 {
		h.markSent(ctx, log, msg)
		log.Info("Email sent successfully", "successCount", successCount, "totalRecipients", len(recipients))
		return nil
	}

	return h.fail(ctx, log, msg, lastErr)
}

// processDirectEmail sends to the recipient_email on the email record (auth emails, etc.)
func (h *Handler) processDirectEmail(ctx context.Context, log *slog.Logger, msg *models.Email) error {
	if msg.RecipientEmail == nil || *msg.RecipientEmail == "" {
		return h.fail(ctx, log, msg, errors.New("no recipient_email set for direct email"))
	}

	to := *msg.RecipientEmail
	if err := h.sendAndRecord(ctx, log, msg, to, msg.Subject, msg.Message); err != nil {
		return h.fail(ctx, log, msg, err)
	}

	h.markSent(ctx, log, msg)
	log.Info("Email sent successfully", "recipient", to)
	return nil
}

// sendAndRecord sends an email and records the delivery attempt
func (h *Handler) sendAndRecord(ctx context.Context, log *slog.Logger, msg *models.Email, to, subject, body string) error {
	attempt := &models.DeliveryAttempt{
		MessageID:      msg.ID,
		RecipientEmail: to,
		AttemptedAt:    time.Now().UTC(),
	}

	sendCtx, cancelSend := context.WithTimeout(ctx, h.sendTimeout)
	err := h.emailClient.SendEmail(sendCtx, to, subject, body)
	cancelSend()
	if err != nil {
		attempt.Status = models.DeliveryStatusFailed
		errMsg := err.Error()
		attempt.ErrorMessage = &errMsg
	} else {
		attempt.Status = models.DeliveryStatusSuccess
	}

	writeCtx, cancelWrite := h.detached(ctx)
	defer cancelWrite()
	if recordErr := h.repo.CreateDeliveryAttempt(writeCtx, attempt); recordErr != nil {
		log.Error("Failed to record delivery attempt", "recipient", to, "error", recordErr)
	}

	return err
}

// markSent records the delivery on the email row.
func (h *Handler) markSent(ctx context.Context, log *slog.Logger, msg *models.Email) {
	writeCtx, cancel := h.detached(ctx)
	defer cancel()
	if err := h.repo.UpdateEmailStatus(writeCtx, msg.ID, models.EmailStatusSent, nil); err != nil {
		log.Error("Failed to update email status to sent", "error", err)
	}
}

// fail marks the row failed, which spends attempt Attempts+1: within the ladder it retries, past it it goes to the DLQ.
func (h *Handler) fail(ctx context.Context, log *slog.Logger, msg *models.Email, err error) error {
	// A shutdown leaves the row unmarked, so the consumer's hand-back spends no attempt.
	if errors.Is(ctx.Err(), context.Canceled) {
		return err
	}

	writeCtx, cancel := h.detached(ctx)
	defer cancel()

	errMsg := err.Error()
	if updateErr := h.repo.UpdateEmailStatus(writeCtx, msg.ID, models.EmailStatusFailed, &errMsg); updateErr != nil {
		log.Error("Failed to update email status to failed", "error", updateErr)
		// An unmarked row spent no attempt, so the consumer backs off by receive count.
		return errors.Join(err, updateErr)
	}

	attempt := msg.Attempts + 1
	if attempt > h.maxRetries {
		return queue.Permanent(err)
	}
	return queue.WithAttempt(attempt, err)
}

// detached keeps ctx's values without its cancellation; every outcome write shares one deadline half a send timeout past the sends, leaving the rest for the settle.
func (h *Handler) detached(ctx context.Context) (context.Context, context.CancelFunc) {
	sendDeadline, _ := ctx.Deadline()
	return context.WithDeadline(context.WithoutCancel(ctx), sendDeadline.Add(h.sendTimeout/2))
}

// formatContactFormBody creates the email body from a contact form submission
func (h *Handler) formatContactFormBody(msg *models.Email) string {
	name := ""
	if msg.Name != nil {
		name = *msg.Name
	}
	emailAddr := ""
	if msg.SenderEmail != nil {
		emailAddr = *msg.SenderEmail
	}
	return fmt.Sprintf(`New contact form submission:

From: %s <%s>
Subject: %s

Message:
%s

---
Submitted at: %s
Email ID: %d`,
		name,
		emailAddr,
		msg.Subject,
		msg.Message,
		msg.CreatedAt.Format(time.RFC1123),
		msg.ID,
	)
}
