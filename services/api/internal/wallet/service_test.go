package wallet_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/config"
	"clouddeck/api/internal/database"
	"clouddeck/api/internal/wallet"
)

type stubRepo struct{}

func (stubRepo) GetByUserID(_ context.Context, _ uuid.UUID) (wallet.Wallet, error) {
	return wallet.Wallet{}, wallet.ErrWalletNotFound
}
func (stubRepo) ListTransactionsByUserID(_ context.Context, _ uuid.UUID, _, _ int) ([]wallet.Transaction, error) {
	return nil, nil
}
func (stubRepo) CreditAtomic(_ context.Context, _ wallet.LedgerMutationInput) (wallet.LedgerMutationResult, error) {
	return wallet.LedgerMutationResult{}, nil
}
func (stubRepo) DebitAtomic(_ context.Context, _ wallet.LedgerMutationInput) (wallet.LedgerMutationResult, error) {
	return wallet.LedgerMutationResult{}, nil
}

func TestServiceValidation(t *testing.T) {
	svc := wallet.NewService(stubRepo{})
	ctx := context.Background()
	uid := uuid.New()

	if _, err := svc.Credit(ctx, wallet.LedgerMutationInput{
		UserID:    uid,
		Type:      wallet.TxTypeTopup,
		AmountIDR: 0,
		Reference: "ref-1",
	}); !errors.Is(err, wallet.ErrInvalidAmount) {
		t.Errorf("expected ErrInvalidAmount for 0 credit, got %v", err)
	}

	if _, err := svc.Credit(ctx, wallet.LedgerMutationInput{
		UserID:    uid,
		Type:      wallet.TxTypeTopup,
		AmountIDR: -1000,
		Reference: "ref-2",
	}); !errors.Is(err, wallet.ErrInvalidAmount) {
		t.Errorf("expected ErrInvalidAmount for negative credit, got %v", err)
	}

	if _, err := svc.Credit(ctx, wallet.LedgerMutationInput{
		UserID:    uid,
		Type:      wallet.TxTypeTopup,
		AmountIDR: 10000,
		Reference: "   ",
	}); !errors.Is(err, wallet.ErrInvalidReference) {
		t.Errorf("expected ErrInvalidReference for blank reference, got %v", err)
	}

	if _, err := svc.Debit(ctx, wallet.LedgerMutationInput{
		UserID:    uid,
		Type:      wallet.TxTypeTopup, // topup is not a valid debit type
		AmountIDR: 10000,
		Reference: "ref-3",
	}); !errors.Is(err, wallet.ErrInvalidTxType) {
		t.Errorf("expected ErrInvalidTxType for topup debit, got %v", err)
	}
}

func TestPostgresWalletConcurrencyAndIdempotency(t *testing.T) {
	// Load root .env if present (services/api/internal/wallet -> ../../../../.env).
	_ = godotenv.Load("../../../../.env")
	cfg, err := config.Load()
	if err != nil {
		t.Skipf("skipping postgres integration test: %v", err)
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Skipf("skipping postgres integration test (DB unreachable): %v", err)
	}
	defer pool.Close()

	authRepo := auth.NewPostgresRepository(pool)
	walletRepo := wallet.NewPostgresRepository(pool)
	walletSvc := wallet.NewService(walletRepo)

	// 1. Registering a user automatically creates a wallet with 0 IDR balance.
	email := fmt.Sprintf("wallet_test_%s@example.com", uuid.NewString()[:8])
	user, err := authRepo.CreateUser(ctx, "Wallet Tester", email, "hashed_pw", "user")
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	t.Cleanup(func() {
		// Delete wallet_transactions first (ON DELETE RESTRICT), then user (cascades wallet).
		_, _ = pool.Exec(context.Background(), `DELETE FROM wallet_transactions WHERE user_id = $1`, user.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, user.ID)
	})

	initialWallet, err := walletSvc.GetWallet(ctx, user.ID)
	if err != nil {
		t.Fatalf("expected auto-created wallet for new user, got error: %v", err)
	}
	if initialWallet.BalanceIDR != 0 {
		t.Fatalf("expected initial balance 0, got %d", initialWallet.BalanceIDR)
	}

	// 2. Concurrent idempotency test: 10 goroutines send the SAME top-up reference.
	// Balance must be credited EXACTLY ONCE (+100_000 IDR).
	const workers = 10
	sharedRef := "topup_idem_" + uuid.NewString()
	var (
		wg            sync.WaitGroup
		appliedCount  atomic.Int32
		replayedCount atomic.Int32
		errCount      atomic.Int32
	)

	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			res, err := walletSvc.Credit(ctx, wallet.LedgerMutationInput{
				UserID:    user.ID,
				Type:      wallet.TxTypeTopup,
				AmountIDR: 100_000,
				Reference: sharedRef,
			})
			if err != nil {
				errCount.Add(1)
				t.Errorf("concurrent credit failed unexpectedly: %v", err)
				return
			}
			if res.AlreadyApplied {
				replayedCount.Add(1)
			} else {
				appliedCount.Add(1)
			}
		}()
	}
	wg.Wait()

	if errCount.Load() != 0 {
		t.Fatalf("expected 0 errors in idempotent credit, got %d", errCount.Load())
	}
	if appliedCount.Load() != 1 || replayedCount.Load() != workers-1 {
		t.Fatalf("expected 1 applied and %d replayed, got applied=%d replayed=%d",
			workers-1, appliedCount.Load(), replayedCount.Load())
	}

	afterCredit, err := walletSvc.GetWallet(ctx, user.ID)
	if err != nil {
		t.Fatalf("get wallet after credit failed: %v", err)
	}
	if afterCredit.BalanceIDR != 100_000 {
		t.Fatalf("expected balance 100000 after idempotent credit, got %d", afterCredit.BalanceIDR)
	}

	// 3. Concurrent debit race test: balance is 100_000 IDR.
	// 10 goroutines each try to debit 30_000 IDR with unique references.
	// Exactly 3 must succeed (-90_000), 7 must fail with ErrInsufficientBalance, final balance = 10_000 (never negative).
	var (
		debitSuccess      atomic.Int32
		debitInsufficient atomic.Int32
		debitOtherErr     atomic.Int32
	)

	wg.Add(workers)
	for i := 0; i < workers; i++ {
		idx := i
		go func() {
			defer wg.Done()
			_, err := walletSvc.Debit(ctx, wallet.LedgerMutationInput{
				UserID:    user.ID,
				Type:      wallet.TxTypePurchase,
				AmountIDR: 30_000,
				Reference: fmt.Sprintf("purchase_race_%s_%d", uuid.NewString()[:8], idx),
			})
			switch {
			case err == nil:
				debitSuccess.Add(1)
			case errors.Is(err, wallet.ErrInsufficientBalance):
				debitInsufficient.Add(1)
			default:
				debitOtherErr.Add(1)
				t.Errorf("unexpected debit error: %v", err)
			}
		}()
	}
	wg.Wait()

	if debitOtherErr.Load() != 0 {
		t.Fatalf("expected 0 unexpected debit errors, got %d", debitOtherErr.Load())
	}
	if debitSuccess.Load() != 3 || debitInsufficient.Load() != 7 {
		t.Fatalf("expected 3 successful debits and 7 insufficient balance errors, got success=%d insufficient=%d",
			debitSuccess.Load(), debitInsufficient.Load())
	}

	finalWallet, err := walletSvc.GetWallet(ctx, user.ID)
	if err != nil {
		t.Fatalf("get final wallet failed: %v", err)
	}
	if finalWallet.BalanceIDR != 10_000 {
		t.Fatalf("expected final balance 10000, got %d", finalWallet.BalanceIDR)
	}

	// 4. Ledger entries count must match: 1 topup + 3 succeeded purchases = 4 transactions.
	txs, _, _, err := walletSvc.ListTransactions(ctx, user.ID, 20, 0)
	if err != nil {
		t.Fatalf("list transactions failed: %v", err)
	}
	if len(txs) != 4 {
		t.Fatalf("expected 4 ledger transactions, got %d", len(txs))
	}
}
