package wallet

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository abstracts persistence for wallets and ledger transactions.
type Repository interface {
	GetByUserID(ctx context.Context, userID uuid.UUID) (Wallet, error)
	ListTransactionsByUserID(ctx context.Context, userID uuid.UUID, limit, offset int) ([]Transaction, error)
	CreditAtomic(ctx context.Context, input LedgerMutationInput) (LedgerMutationResult, error)
	DebitAtomic(ctx context.Context, input LedgerMutationInput) (LedgerMutationResult, error)
}

// PostgresRepository implements Repository with row-level locking (SELECT ... FOR UPDATE).
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) GetByUserID(ctx context.Context, userID uuid.UUID) (Wallet, error) {
	const query = `
		SELECT id, user_id, balance_idr, created_at, updated_at
		FROM wallets
		WHERE user_id = $1
	`

	var w Wallet
	err := r.pool.QueryRow(ctx, query, userID).Scan(
		&w.ID, &w.UserID, &w.BalanceIDR, &w.CreatedAt, &w.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Wallet{}, ErrWalletNotFound
		}
		return Wallet{}, fmt.Errorf("get wallet by user_id: %w", err)
	}

	return w, nil
}

func (r *PostgresRepository) ListTransactionsByUserID(ctx context.Context, userID uuid.UUID, limit, offset int) ([]Transaction, error) {
	const query = `
		SELECT id, wallet_id, user_id, type, status, amount_idr, reference,
		       provider, provider_reference, description, created_at, updated_at
		FROM wallet_transactions
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := r.pool.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list wallet transactions: %w", err)
	}
	defer rows.Close()

	txs := make([]Transaction, 0)
	for rows.Next() {
		var t Transaction
		if err := rows.Scan(
			&t.ID, &t.WalletID, &t.UserID, &t.Type, &t.Status, &t.AmountIDR, &t.Reference,
			&t.Provider, &t.ProviderReference, &t.Description, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan wallet transaction: %w", err)
		}
		txs = append(txs, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate wallet transactions: %w", err)
	}

	return txs, nil
}

// CreditAtomic locks the user's wallet row, enforces idempotency on reference,
// settles/inserts the ledger entry, and increments balance_idr atomically.
func (r *PostgresRepository) CreditAtomic(ctx context.Context, input LedgerMutationInput) (LedgerMutationResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return LedgerMutationResult{}, fmt.Errorf("begin credit tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// Lock wallet row first so concurrent operations for this user serialize cleanly.
	w, err := lockWalletForUpdate(ctx, tx, input.UserID)
	if err != nil {
		return LedgerMutationResult{}, err
	}

	existing, found, err := findTxByReference(ctx, tx, input.Reference)
	if err != nil {
		return LedgerMutationResult{}, err
	}

	if found {
		if existing.UserID != input.UserID || existing.AmountIDR != input.AmountIDR {
			return LedgerMutationResult{}, ErrReferenceConflict
		}
		if existing.Status == TxStatusSucceeded {
			// Idempotent replay: already credited once, do not credit again.
			return LedgerMutationResult{
				Wallet:         w,
				Transaction:    existing,
				AlreadyApplied: true,
			}, nil
		}
		if existing.Status != TxStatusPending {
			return LedgerMutationResult{}, ErrReferenceConflict
		}

		// Settle existing pending transaction (used by payment webhook settlement).
		const settleQuery = `
			UPDATE wallet_transactions
			SET status = $2,
			    provider = COALESCE($3, provider),
			    provider_reference = COALESCE($4, provider_reference),
			    updated_at = NOW()
			WHERE id = $1
			RETURNING id, wallet_id, user_id, type, status, amount_idr, reference,
			          provider, provider_reference, description, created_at, updated_at
		`
		var settled Transaction
		if err := tx.QueryRow(ctx, settleQuery, existing.ID, TxStatusSucceeded, input.Provider, input.ProviderReference).Scan(
			&settled.ID, &settled.WalletID, &settled.UserID, &settled.Type, &settled.Status, &settled.AmountIDR,
			&settled.Reference, &settled.Provider, &settled.ProviderReference, &settled.Description,
			&settled.CreatedAt, &settled.UpdatedAt,
		); err != nil {
			return LedgerMutationResult{}, fmt.Errorf("settle pending credit tx: %w", err)
		}

		updatedWallet, err := updateWalletBalance(ctx, tx, w.ID, input.AmountIDR)
		if err != nil {
			return LedgerMutationResult{}, err
		}

		if err := tx.Commit(ctx); err != nil {
			return LedgerMutationResult{}, fmt.Errorf("commit credit tx: %w", err)
		}

		return LedgerMutationResult{
			Wallet:         updatedWallet,
			Transaction:    settled,
			AlreadyApplied: false,
		}, nil
	}

	ledgerTx, err := insertSucceededTx(ctx, tx, w.ID, input)
	if err != nil {
		return LedgerMutationResult{}, err
	}

	updatedWallet, err := updateWalletBalance(ctx, tx, w.ID, input.AmountIDR)
	if err != nil {
		return LedgerMutationResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return LedgerMutationResult{}, fmt.Errorf("commit credit tx: %w", err)
	}

	return LedgerMutationResult{
		Wallet:         updatedWallet,
		Transaction:    ledgerTx,
		AlreadyApplied: false,
	}, nil
}

// DebitAtomic locks the user's wallet row, enforces idempotency on reference,
// ensures balance_idr never becomes negative, inserts the ledger entry, and decrements balance_idr atomically.
func (r *PostgresRepository) DebitAtomic(ctx context.Context, input LedgerMutationInput) (LedgerMutationResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return LedgerMutationResult{}, fmt.Errorf("begin debit tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	w, err := lockWalletForUpdate(ctx, tx, input.UserID)
	if err != nil {
		return LedgerMutationResult{}, err
	}

	existing, found, err := findTxByReference(ctx, tx, input.Reference)
	if err != nil {
		return LedgerMutationResult{}, err
	}

	if found {
		if existing.UserID != input.UserID || existing.AmountIDR != input.AmountIDR || existing.Status != TxStatusSucceeded {
			return LedgerMutationResult{}, ErrReferenceConflict
		}
		// Idempotent replay: already debited once.
		return LedgerMutationResult{
			Wallet:         w,
			Transaction:    existing,
			AlreadyApplied: true,
		}, nil
	}

	if w.BalanceIDR < input.AmountIDR {
		return LedgerMutationResult{}, ErrInsufficientBalance
	}

	ledgerTx, err := insertSucceededTx(ctx, tx, w.ID, input)
	if err != nil {
		return LedgerMutationResult{}, err
	}

	updatedWallet, err := updateWalletBalance(ctx, tx, w.ID, -input.AmountIDR)
	if err != nil {
		return LedgerMutationResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return LedgerMutationResult{}, fmt.Errorf("commit debit tx: %w", err)
	}

	return LedgerMutationResult{
		Wallet:         updatedWallet,
		Transaction:    ledgerTx,
		AlreadyApplied: false,
	}, nil
}

func lockWalletForUpdate(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (Wallet, error) {
	const query = `
		SELECT id, user_id, balance_idr, created_at, updated_at
		FROM wallets
		WHERE user_id = $1
		FOR UPDATE
	`
	var w Wallet
	err := tx.QueryRow(ctx, query, userID).Scan(
		&w.ID, &w.UserID, &w.BalanceIDR, &w.CreatedAt, &w.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Wallet{}, ErrWalletNotFound
		}
		return Wallet{}, fmt.Errorf("lock wallet for update: %w", err)
	}
	return w, nil
}

func findTxByReference(ctx context.Context, tx pgx.Tx, reference string) (Transaction, bool, error) {
	const query = `
		SELECT id, wallet_id, user_id, type, status, amount_idr, reference,
		       provider, provider_reference, description, created_at, updated_at
		FROM wallet_transactions
		WHERE reference = $1
	`
	var t Transaction
	err := tx.QueryRow(ctx, query, reference).Scan(
		&t.ID, &t.WalletID, &t.UserID, &t.Type, &t.Status, &t.AmountIDR, &t.Reference,
		&t.Provider, &t.ProviderReference, &t.Description, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Transaction{}, false, nil
		}
		return Transaction{}, false, fmt.Errorf("find tx by reference: %w", err)
	}
	return t, true, nil
}

func insertSucceededTx(ctx context.Context, tx pgx.Tx, walletID uuid.UUID, input LedgerMutationInput) (Transaction, error) {
	const query = `
		INSERT INTO wallet_transactions
			(wallet_id, user_id, type, status, amount_idr, reference, provider, provider_reference, description)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, wallet_id, user_id, type, status, amount_idr, reference,
		          provider, provider_reference, description, created_at, updated_at
	`
	var t Transaction
	err := tx.QueryRow(ctx, query,
		walletID, input.UserID, input.Type, TxStatusSucceeded, input.AmountIDR,
		input.Reference, input.Provider, input.ProviderReference, input.Description,
	).Scan(
		&t.ID, &t.WalletID, &t.UserID, &t.Type, &t.Status, &t.AmountIDR, &t.Reference,
		&t.Provider, &t.ProviderReference, &t.Description, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return Transaction{}, fmt.Errorf("insert ledger tx: %w", err)
	}
	return t, nil
}

func updateWalletBalance(ctx context.Context, tx pgx.Tx, walletID uuid.UUID, deltaIDR int64) (Wallet, error) {
	const query = `
		UPDATE wallets
		SET balance_idr = balance_idr + $2,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, user_id, balance_idr, created_at, updated_at
	`
	var w Wallet
	err := tx.QueryRow(ctx, query, walletID, deltaIDR).Scan(
		&w.ID, &w.UserID, &w.BalanceIDR, &w.CreatedAt, &w.UpdatedAt,
	)
	if err != nil {
		return Wallet{}, fmt.Errorf("update wallet balance: %w", err)
	}
	return w, nil
}
