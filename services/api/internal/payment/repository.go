package payment

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"clouddeck/api/internal/wallet"
)

// Repository manages pending top-up transactions and webhook audit events.
type Repository interface {
	CreatePendingTopup(ctx context.Context, userID uuid.UUID, amountIDR int64, reference, provider, description string) (wallet.Transaction, error)
	AttachProviderReference(ctx context.Context, txID uuid.UUID, providerRef string) (wallet.Transaction, error)
	FindTopupByIDForUser(ctx context.Context, txID, userID uuid.UUID) (wallet.Transaction, error)
	FindTopupByReference(ctx context.Context, reference string) (wallet.Transaction, error)
	UpdatePendingTopupStatus(ctx context.Context, txID uuid.UUID, newStatus string, providerRef *string) error
	HasProcessedEvent(ctx context.Context, provider, providerEventID string) (bool, error)
	RecordPaymentEvent(ctx context.Context, rec PaymentEventRecord) error
}

// PostgresRepository implements Repository using pgxpool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) CreatePendingTopup(ctx context.Context, userID uuid.UUID, amountIDR int64, reference, provider, description string) (wallet.Transaction, error) {
	const query = `
		INSERT INTO wallet_transactions
			(wallet_id, user_id, type, status, amount_idr, reference, provider, description)
		SELECT w.id, w.user_id, $2, $3, $4, $5, $6, $7
		FROM wallets w
		WHERE w.user_id = $1
		RETURNING id, wallet_id, user_id, type, status, amount_idr, reference,
		          provider, provider_reference, description, created_at, updated_at
	`

	var t wallet.Transaction
	err := r.pool.QueryRow(ctx, query,
		userID, wallet.TxTypeTopup, wallet.TxStatusPending, amountIDR, reference, provider, description,
	).Scan(
		&t.ID, &t.WalletID, &t.UserID, &t.Type, &t.Status, &t.AmountIDR, &t.Reference,
		&t.Provider, &t.ProviderReference, &t.Description, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return wallet.Transaction{}, wallet.ErrWalletNotFound
		}
		return wallet.Transaction{}, fmt.Errorf("create pending topup: %w", err)
	}
	return t, nil
}

func (r *PostgresRepository) AttachProviderReference(ctx context.Context, txID uuid.UUID, providerRef string) (wallet.Transaction, error) {
	const query = `
		UPDATE wallet_transactions
		SET provider_reference = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id, wallet_id, user_id, type, status, amount_idr, reference,
		          provider, provider_reference, description, created_at, updated_at
	`
	var t wallet.Transaction
	err := r.pool.QueryRow(ctx, query, txID, providerRef).Scan(
		&t.ID, &t.WalletID, &t.UserID, &t.Type, &t.Status, &t.AmountIDR, &t.Reference,
		&t.Provider, &t.ProviderReference, &t.Description, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return wallet.Transaction{}, fmt.Errorf("attach provider reference: %w", err)
	}
	return t, nil
}

func (r *PostgresRepository) FindTopupByIDForUser(ctx context.Context, txID, userID uuid.UUID) (wallet.Transaction, error) {
	const query = `
		SELECT id, wallet_id, user_id, type, status, amount_idr, reference,
		       provider, provider_reference, description, created_at, updated_at
		FROM wallet_transactions
		WHERE id = $1 AND user_id = $2 AND type = $3
	`
	var t wallet.Transaction
	err := r.pool.QueryRow(ctx, query, txID, userID, wallet.TxTypeTopup).Scan(
		&t.ID, &t.WalletID, &t.UserID, &t.Type, &t.Status, &t.AmountIDR, &t.Reference,
		&t.Provider, &t.ProviderReference, &t.Description, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return wallet.Transaction{}, ErrTopupNotFound
		}
		return wallet.Transaction{}, fmt.Errorf("find topup by id: %w", err)
	}
	return t, nil
}

func (r *PostgresRepository) FindTopupByReference(ctx context.Context, reference string) (wallet.Transaction, error) {
	const query = `
		SELECT id, wallet_id, user_id, type, status, amount_idr, reference,
		       provider, provider_reference, description, created_at, updated_at
		FROM wallet_transactions
		WHERE reference = $1 AND type = $2
	`
	var t wallet.Transaction
	err := r.pool.QueryRow(ctx, query, reference, wallet.TxTypeTopup).Scan(
		&t.ID, &t.WalletID, &t.UserID, &t.Type, &t.Status, &t.AmountIDR, &t.Reference,
		&t.Provider, &t.ProviderReference, &t.Description, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return wallet.Transaction{}, ErrTopupNotFound
		}
		return wallet.Transaction{}, fmt.Errorf("find topup by reference: %w", err)
	}
	return t, nil
}

func (r *PostgresRepository) UpdatePendingTopupStatus(ctx context.Context, txID uuid.UUID, newStatus string, providerRef *string) error {
	const query = `
		UPDATE wallet_transactions
		SET status = $2,
		    provider_reference = COALESCE($3, provider_reference),
		    updated_at = NOW()
		WHERE id = $1 AND status = $4
	`
	if _, err := r.pool.Exec(ctx, query, txID, newStatus, providerRef, wallet.TxStatusPending); err != nil {
		return fmt.Errorf("update pending topup status: %w", err)
	}
	return nil
}

func (r *PostgresRepository) HasProcessedEvent(ctx context.Context, provider, providerEventID string) (bool, error) {
	if providerEventID == "" {
		return false, nil
	}
	const query = `
		SELECT EXISTS (
			SELECT 1 FROM payment_events
			WHERE provider = $1 AND provider_event_id = $2
		)
	`
	var exists bool
	if err := r.pool.QueryRow(ctx, query, provider, providerEventID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check processed payment event: %w", err)
	}
	return exists, nil
}

func (r *PostgresRepository) RecordPaymentEvent(ctx context.Context, rec PaymentEventRecord) error {
	const query = `
		INSERT INTO payment_events
			(provider, provider_event_id, transaction_id, event_type, processing_status, processed_at, payload_redacted)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := r.pool.Exec(ctx, query,
		rec.Provider, rec.ProviderEventID, rec.TransactionID,
		rec.EventType, rec.ProcessingStatus, rec.ProcessedAt, rec.PayloadRedacted,
	)
	if err != nil {
		// Ignore unique constraint race on (provider, provider_event_id) for idempotent audit logging.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil
		}
		return fmt.Errorf("record payment event: %w", err)
	}
	return nil
}
