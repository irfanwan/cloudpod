package deployment_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/config"
	"clouddeck/api/internal/database"
	"clouddeck/api/internal/deployment"
	"clouddeck/api/internal/wallet"
)

type failingRuntime struct{}

func (failingRuntime) CreateAndStart(_ context.Context, _ deployment.RuntimeCreateSpec) (deployment.RuntimeInfo, error) {
	return deployment.RuntimeInfo{}, deployment.ErrRuntimeFailed
}
func (failingRuntime) Start(_ context.Context, _ string, _ int) (deployment.RuntimeInfo, error) {
	return deployment.RuntimeInfo{}, deployment.ErrRuntimeFailed
}
func (failingRuntime) Stop(_ context.Context, _ string) error { return nil }
func (failingRuntime) Inspect(_ context.Context, _ string, _ int) (deployment.RuntimeInfo, error) {
	return deployment.RuntimeInfo{}, nil
}
func (failingRuntime) StopAndRemove(_ context.Context, _ string) error { return nil }

type mockRunningRuntime struct {
	lastSpec deployment.RuntimeCreateSpec
}

func (m *mockRunningRuntime) CreateAndStart(_ context.Context, spec deployment.RuntimeCreateSpec) (deployment.RuntimeInfo, error) {
	m.lastSpec = spec
	return deployment.RuntimeInfo{
		RuntimeID:  "mock-" + spec.DeploymentID.String()[:12],
		Status:     deployment.StatusRunning,
		PublicPort: 35678,
	}, nil
}

func (m *mockRunningRuntime) Start(_ context.Context, runtimeID string, _ int) (deployment.RuntimeInfo, error) {
	return deployment.RuntimeInfo{
		RuntimeID:  runtimeID,
		Status:     deployment.StatusRunning,
		PublicPort: 35679,
	}, nil
}

func (m *mockRunningRuntime) Stop(_ context.Context, _ string) error { return nil }

func (m *mockRunningRuntime) Inspect(_ context.Context, runtimeID string, _ int) (deployment.RuntimeInfo, error) {
	return deployment.RuntimeInfo{
		RuntimeID:  runtimeID,
		Status:     deployment.StatusRunning,
		PublicPort: 35678,
	}, nil
}

func (m *mockRunningRuntime) StopAndRemove(_ context.Context, _ string) error { return nil }

func TestDeploymentBillingCatalogAndOwnership(t *testing.T) {
	_ = godotenv.Load("../../../../.env")
	cfg, err := config.Load()
	if err != nil {
		t.Skipf("skipping deployment integration test: %v", err)
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Skipf("skipping deployment integration test (DB unreachable): %v", err)
	}
	defer pool.Close()

	authRepo := auth.NewPostgresRepository(pool)
	walletRepo := wallet.NewPostgresRepository(pool)
	walletSvc := wallet.NewService(walletRepo)
	deployRepo := deployment.NewPostgresRepository(pool)

	userA, err := authRepo.CreateUser(ctx, "Owner A", fmt.Sprintf("dep_a_%s@example.com", uuid.NewString()[:8]), "hash", "user")
	if err != nil {
		t.Fatalf("create user A failed: %v", err)
	}
	userB, err := authRepo.CreateUser(ctx, "Other B", fmt.Sprintf("dep_b_%s@example.com", uuid.NewString()[:8]), "hash", "user")
	if err != nil {
		t.Fatalf("create user B failed: %v", err)
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id IN ($1, $2)`, userA.ID, userB.ID)
	})

	mockRT := &mockRunningRuntime{}
	deploySvc := deployment.NewService(deployRepo, mockRT, walletSvc)

	// 1. Disallowed/arbitrary template MUST be rejected.
	if _, err := deploySvc.CreateDeployment(ctx, userA.ID, deployment.CreateDeploymentInput{
		TemplateSlug: "alpine:latest; rm -rf /",
		Name:         "evil-app",
		PlanSlug:     "starter",
		Region:       "id-jakarta",
	}); !errors.Is(err, deployment.ErrTemplateNotFound) {
		t.Fatalf("expected ErrTemplateNotFound for disallowed template, got %v", err)
	}

	// 2. Coming soon template MUST be rejected.
	if _, err := deploySvc.CreateDeployment(ctx, userA.ID, deployment.CreateDeploymentInput{
		TemplateSlug: "hermes",
		Name:         "my-hermes",
		PlanSlug:     "starter",
		Region:       "id-jakarta",
	}); !errors.Is(err, deployment.ErrTemplateComingSoon) {
		t.Fatalf("expected ErrTemplateComingSoon for hermes, got %v", err)
	}

	// 3. Disabled region MUST be rejected.
	if _, err := deploySvc.CreateDeployment(ctx, userA.ID, deployment.CreateDeploymentInput{
		TemplateSlug: "n8n",
		Name:         "my-n8n-sg",
		PlanSlug:     "starter",
		Region:       "sg-singapore",
	}); !errors.Is(err, deployment.ErrInvalidRegion) {
		t.Fatalf("expected ErrInvalidRegion for sg-singapore, got %v", err)
	}

	// 4. Insufficient wallet balance MUST be rejected before provisioning.
	if _, err := deploySvc.CreateDeployment(ctx, userA.ID, deployment.CreateDeploymentInput{
		TemplateSlug: "n8n",
		Name:         "no-balance-n8n",
		PlanSlug:     "starter",
		Region:       "id-jakarta",
	}); !errors.Is(err, deployment.ErrInsufficientBalance) {
		t.Fatalf("expected ErrInsufficientBalance when wallet is 0, got %v", err)
	}

	// Top up User A with Rp 50.000.
	fundingDesc := "Test funding"
	_, err = walletSvc.Credit(ctx, wallet.LedgerMutationInput{
		UserID:      userA.ID,
		Type:        wallet.TxTypeTopup,
		AmountIDR:   50000,
		Reference:   "test-topup-" + uuid.NewString(),
		Description: &fundingDesc,
	})
	if err != nil {
		t.Fatalf("credit wallet failed: %v", err)
	}

	// 5. Runtime failure MUST automatically refund the debited amount.
	failSvc := deployment.NewService(deployRepo, failingRuntime{}, walletSvc)
	if _, err := failSvc.CreateDeployment(ctx, userA.ID, deployment.CreateDeploymentInput{
		TemplateSlug: "n8n",
		Name:         "will-fail-refund",
		PlanSlug:     "starter",
		Region:       "id-jakarta",
	}); !errors.Is(err, deployment.ErrRuntimeFailed) {
		t.Fatalf("expected ErrRuntimeFailed, got %v", err)
	}
	wAfterFail, err := walletSvc.GetWallet(ctx, userA.ID)
	if err != nil {
		t.Fatalf("get wallet after failure failed: %v", err)
	}
	if wAfterFail.BalanceIDR != 50000 {
		t.Fatalf("expected full refund to 50000 IDR after runtime failure, got %d", wAfterFail.BalanceIDR)
	}

	// 6. Successful n8n deployment on Standard plan (Rp 25.000) debits wallet and sets plan/region/expiry.
	dep, err := deploySvc.CreateDeployment(ctx, userA.ID, deployment.CreateDeploymentInput{
		TemplateSlug: "n8n",
		Name:         "My n8n Workflow",
		PlanSlug:     "standard",
		Region:       "id-jakarta",
	})
	if err != nil {
		t.Fatalf("CreateDeployment failed: %v", err)
	}
	if dep.Status != deployment.StatusRunning {
		t.Fatalf("expected status running, got %s", dep.Status)
	}
	if dep.PlanSlug != "standard" || dep.PriceIDR != 25000 || dep.Region != "id-jakarta" || dep.ExpiresAt == nil {
		t.Fatalf("unexpected deployment metadata: %+v", dep)
	}
	if mockRT.lastSpec.CPULimit != 1.5 || mockRT.lastSpec.MemoryLimitMB != 1536 {
		t.Fatalf("expected standard plan limits (1.5 CPU, 1536 MB), got %+v", mockRT.lastSpec)
	}

	wAfterDeploy, err := walletSvc.GetWallet(ctx, userA.ID)
	if err != nil {
		t.Fatalf("get wallet after deploy failed: %v", err)
	}
	if wAfterDeploy.BalanceIDR != 25000 {
		t.Fatalf("expected wallet balance 25000 after 25000 deploy, got %d", wAfterDeploy.BalanceIDR)
	}

	// 7. Ownership check: User B MUST NOT view or stop User A's deployment.
	if _, err := deploySvc.GetDeployment(ctx, userB.ID, dep.ID); !errors.Is(err, deployment.ErrDeploymentNotFound) {
		t.Fatalf("expected ErrDeploymentNotFound when User B inspects User A deployment, got %v", err)
	}
	if _, err := deploySvc.StopDeployment(ctx, userB.ID, dep.ID); !errors.Is(err, deployment.ErrDeploymentNotFound) {
		t.Fatalf("expected ErrDeploymentNotFound when User B stops User A deployment, got %v", err)
	}

	// 8. Owner stops deployment -> starts it again (no extra charge) -> stops -> deletes.
	stopped, err := deploySvc.StopDeployment(ctx, userA.ID, dep.ID)
	if err != nil {
		t.Fatalf("StopDeployment failed: %v", err)
	}
	if stopped.Status != deployment.StatusStopped || stopped.StoppedAt == nil {
		t.Fatalf("expected status stopped with stopped_at set, got %+v", stopped)
	}

	restarted, err := deploySvc.StartDeployment(ctx, userA.ID, dep.ID)
	if err != nil {
		t.Fatalf("StartDeployment failed: %v", err)
	}
	if restarted.Status != deployment.StatusRunning || restarted.PublicPort == nil || *restarted.PublicPort != 35679 {
		t.Fatalf("expected restarted deployment running on port 35679, got %+v", restarted)
	}

	if _, err := deploySvc.StopDeployment(ctx, userA.ID, dep.ID); err != nil {
		t.Fatalf("second StopDeployment failed: %v", err)
	}
	if err := deploySvc.DeleteDeployment(ctx, userA.ID, dep.ID); err != nil {
		t.Fatalf("DeleteDeployment failed: %v", err)
	}
}
