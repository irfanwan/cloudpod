package wallet

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

// Service encapsulates wallet and ledger business rules.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetWallet(ctx context.Context, userID uuid.UUID) (Wallet, error) {
	return s.repo.GetByUserID(ctx, userID)
}

func (s *Service) ListTransactions(ctx context.Context, userID uuid.UUID, limit, offset int) ([]Transaction, int, int, error) {
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	if offset < 0 {
		offset = 0
	}

	txs, err := s.repo.ListTransactionsByUserID(ctx, userID, limit, offset)
	if err != nil {
		return nil, limit, offset, err
	}
	return txs, limit, offset, nil
}

// Credit atomically adds positive integer IDR to a user's wallet with idempotency on Reference.
func (s *Service) Credit(ctx context.Context, input LedgerMutationInput) (LedgerMutationResult, error) {
	if err := validateCreditInput(&input); err != nil {
		return LedgerMutationResult{}, err
	}
	return s.repo.CreditAtomic(ctx, input)
}

// Debit atomically subtracts positive integer IDR from a user's wallet with idempotency on Reference.
func (s *Service) Debit(ctx context.Context, input LedgerMutationInput) (LedgerMutationResult, error) {
	if err := validateDebitInput(&input); err != nil {
		return LedgerMutationResult{}, err
	}
	return s.repo.DebitAtomic(ctx, input)
}

func validateCreditInput(input *LedgerMutationInput) error {
	if input.AmountIDR <= 0 {
		return ErrInvalidAmount
	}
	input.Reference = strings.TrimSpace(input.Reference)
	if input.Reference == "" {
		return ErrInvalidReference
	}
	switch input.Type {
	case TxTypeTopup, TxTypeRefund, TxTypeAdjustment:
		return nil
	default:
		return ErrInvalidTxType
	}
}

func validateDebitInput(input *LedgerMutationInput) error {
	if input.AmountIDR <= 0 {
		return ErrInvalidAmount
	}
	input.Reference = strings.TrimSpace(input.Reference)
	if input.Reference == "" {
		return ErrInvalidReference
	}
	switch input.Type {
	case TxTypePurchase, TxTypeAdjustment:
		return nil
	default:
		return ErrInvalidTxType
	}
}
