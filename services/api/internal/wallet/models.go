package wallet

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	TxTypeTopup      = "topup"
	TxTypePurchase   = "purchase"
	TxTypeRefund     = "refund"
	TxTypeAdjustment = "adjustment"

	TxStatusPending   = "pending"
	TxStatusSucceeded = "succeeded"
	TxStatusFailed    = "failed"
	TxStatusCancelled = "cancelled"
)

var (
	ErrWalletNotFound      = errors.New("wallet not found")
	ErrInsufficientBalance = errors.New("insufficient wallet balance")
	ErrInvalidAmount       = errors.New("amount must be greater than zero")
	ErrInvalidReference    = errors.New("transaction reference is required")
	ErrInvalidTxType       = errors.New("invalid transaction type")
	ErrReferenceConflict   = errors.New("transaction reference conflicts with existing record")
)

// Wallet represents a user's IDR balance stored strictly as integer rupiah (BIGINT).
type Wallet struct {
	ID         uuid.UUID `json:"id"`
	UserID     uuid.UUID `json:"user_id"`
	BalanceIDR int64     `json:"balance_idr"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Transaction represents an immutable ledger entry in wallet_transactions.
type Transaction struct {
	ID                uuid.UUID `json:"id"`
	WalletID          uuid.UUID `json:"wallet_id"`
	UserID            uuid.UUID `json:"user_id"`
	Type              string    `json:"type"`
	Status            string    `json:"status"`
	AmountIDR         int64     `json:"amount_idr"`
	Reference         string    `json:"reference"`
	Provider          *string   `json:"provider,omitempty"`
	ProviderReference *string   `json:"provider_reference,omitempty"`
	Description       *string   `json:"description,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// LedgerMutationInput describes an atomic credit or debit operation.
type LedgerMutationInput struct {
	UserID            uuid.UUID
	Type              string
	AmountIDR         int64
	Reference         string
	Provider          *string
	ProviderReference *string
	Description       *string
}

// LedgerMutationResult returns the updated wallet, ledger transaction, and whether it was already applied (idempotent replay).
type LedgerMutationResult struct {
	Wallet         Wallet
	Transaction    Transaction
	AlreadyApplied bool
}
