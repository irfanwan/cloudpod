package admin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"clouddeck/api/internal/deployment"
)

var (
	ErrUserNotFound     = errors.New("user not found")
	ErrCannotModifySelf = errors.New("admins cannot delete or demote their own account")
	ErrInvalidRole      = errors.New("role must be 'user' or 'admin'")
)

// UserSummary represents a user record returned to administrators.
type UserSummary struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	Email            string    `json:"email"`
	Role             string    `json:"role"`
	IsActive         bool      `json:"is_active"`
	BalanceIDR       int64     `json:"balance_idr"`
	DeploymentsCount int       `json:"deployments_count"`
	CreatedAt        time.Time `json:"created_at"`
}

// RecentTransaction represents a platform-wide wallet transaction for admin visibility.
type RecentTransaction struct {
	ID        uuid.UUID `json:"id"`
	UserName  string    `json:"user_name"`
	UserEmail string    `json:"user_email"`
	Type      string    `json:"type"`
	Status    string    `json:"status"`
	AmountIDR int64     `json:"amount_idr"`
	Reference string    `json:"reference"`
	CreatedAt time.Time `json:"created_at"`
}

// PlatformOverview summarizes platform-wide metrics for administrators.
type PlatformOverview struct {
	TotalUsers         int                 `json:"total_users"`
	TotalBalanceIDR    int64               `json:"total_balance_idr"`
	RunningContainers  int                 `json:"running_containers"`
	TotalAIUsages      int                 `json:"total_ai_usages"`
	RecentTransactions []RecentTransaction `json:"recent_transactions"`
}

// Repository abstracts admin persistence operations.
type Repository interface {
	GetOverview(ctx context.Context) (PlatformOverview, error)
	ListUsers(ctx context.Context) ([]UserSummary, error)
	UpdateUserRole(ctx context.Context, userID uuid.UUID, role string) (UserSummary, error)
	UpdateUserStatus(ctx context.Context, userID uuid.UUID, isActive bool) (UserSummary, error)
	ListUserRuntimeIDs(ctx context.Context, userID uuid.UUID) ([]string, error)
	DeleteUserCascade(ctx context.Context, userID uuid.UUID) error
	PromoteAdminByEmail(ctx context.Context, email string) error
}

// PostgresRepository implements Repository using pgxpool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) PromoteAdminByEmail(ctx context.Context, email string) error {
	if email == "" {
		return nil
	}
	_, err := r.pool.Exec(ctx, `UPDATE users SET role = 'admin', updated_at = NOW() WHERE email = $1 AND role <> 'admin'`, email)
	return err
}

func (r *PostgresRepository) GetOverview(ctx context.Context) (PlatformOverview, error) {
	var ov PlatformOverview

	const statsQuery = `
		SELECT
			(SELECT COUNT(*)::int FROM users),
			(SELECT COALESCE(SUM(balance_idr), 0)::bigint FROM wallets),
			(SELECT COUNT(*)::int FROM deployments WHERE status = 'running'),
			(SELECT COUNT(*)::int FROM ai_usages)
	`
	if err := r.pool.QueryRow(ctx, statsQuery).Scan(
		&ov.TotalUsers, &ov.TotalBalanceIDR, &ov.RunningContainers, &ov.TotalAIUsages,
	); err != nil {
		return PlatformOverview{}, fmt.Errorf("query admin overview stats: %w", err)
	}

	const txQuery = `
		SELECT t.id, u.name, u.email, t.type, t.status, t.amount_idr, t.reference, t.created_at
		FROM wallet_transactions t
		INNER JOIN users u ON u.id = t.user_id
		ORDER BY t.created_at DESC
		LIMIT 10
	`
	rows, err := r.pool.Query(ctx, txQuery)
	if err != nil {
		return PlatformOverview{}, fmt.Errorf("query admin recent transactions: %w", err)
	}
	defer rows.Close()

	ov.RecentTransactions = make([]RecentTransaction, 0)
	for rows.Next() {
		var tx RecentTransaction
		if err := rows.Scan(
			&tx.ID, &tx.UserName, &tx.UserEmail, &tx.Type, &tx.Status, &tx.AmountIDR, &tx.Reference, &tx.CreatedAt,
		); err != nil {
			return PlatformOverview{}, fmt.Errorf("scan admin recent transaction: %w", err)
		}
		ov.RecentTransactions = append(ov.RecentTransactions, tx)
	}
	return ov, rows.Err()
}

func (r *PostgresRepository) ListUsers(ctx context.Context) ([]UserSummary, error) {
	const query = `
		SELECT u.id, u.name, u.email, u.role, u.is_active,
		       COALESCE(w.balance_idr, 0),
		       (SELECT COUNT(*) FROM deployments d WHERE d.user_id = u.id)::int,
		       u.created_at
		FROM users u
		LEFT JOIN wallets w ON w.user_id = u.id
		ORDER BY u.created_at DESC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list admin users: %w", err)
	}
	defer rows.Close()

	users := make([]UserSummary, 0)
	for rows.Next() {
		var u UserSummary
		if err := rows.Scan(
			&u.ID, &u.Name, &u.Email, &u.Role, &u.IsActive, &u.BalanceIDR, &u.DeploymentsCount, &u.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan admin user: %w", err)
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (r *PostgresRepository) UpdateUserRole(ctx context.Context, userID uuid.UUID, role string) (UserSummary, error) {
	const query = `
		UPDATE users
		SET role = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, email, role, is_active, created_at
	`
	var u UserSummary
	err := r.pool.QueryRow(ctx, query, userID, role).Scan(
		&u.ID, &u.Name, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserSummary{}, ErrUserNotFound
		}
		return UserSummary{}, fmt.Errorf("update user role: %w", err)
	}
	return u, nil
}

// UpdateUserStatus activates or deactivates an account, immediately revoking all active sessions on deactivation.
func (r *PostgresRepository) UpdateUserStatus(ctx context.Context, userID uuid.UUID, isActive bool) (UserSummary, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return UserSummary{}, fmt.Errorf("begin update user status tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const query = `
		UPDATE users
		SET is_active = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, email, role, is_active, created_at
	`
	var u UserSummary
	err = tx.QueryRow(ctx, query, userID, isActive).Scan(
		&u.ID, &u.Name, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserSummary{}, ErrUserNotFound
		}
		return UserSummary{}, fmt.Errorf("update user status: %w", err)
	}

	if !isActive {
		if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
			return UserSummary{}, fmt.Errorf("revoke user sessions: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return UserSummary{}, fmt.Errorf("commit update user status tx: %w", err)
	}
	return u, nil
}

func (r *PostgresRepository) ListUserRuntimeIDs(ctx context.Context, userID uuid.UUID) ([]string, error) {
	const query = `
		SELECT runtime_id
		FROM deployments
		WHERE user_id = $1 AND runtime_id IS NOT NULL AND runtime_id <> ''
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list user runtime ids: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// DeleteUserCascade removes a user and all dependent local POC records in a single transaction.
func (r *PostgresRepository) DeleteUserCascade(ctx context.Context, userID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete user tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `DELETE FROM payment_events WHERE transaction_id IN (SELECT id FROM wallet_transactions WHERE user_id = $1)`, userID); err != nil {
		return fmt.Errorf("delete user payment events: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM wallet_transactions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete user wallet transactions: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM ai_usages WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete user ai usages: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM deployments WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete user deployments: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_sessions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete user sessions: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM wallets WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete user wallet: %w", err)
	}

	tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete user tx: %w", err)
	}
	return nil
}

// Service implements admin user management business rules.
type Service struct {
	repo    Repository
	runtime deployment.ContainerRuntime
}

func NewService(repo Repository, runtime deployment.ContainerRuntime) *Service {
	return &Service{repo: repo, runtime: runtime}
}

func (s *Service) GetOverview(ctx context.Context) (PlatformOverview, error) {
	return s.repo.GetOverview(ctx)
}

func (s *Service) ListUsers(ctx context.Context) ([]UserSummary, error) {
	return s.repo.ListUsers(ctx)
}

func (s *Service) UpdateUserRole(ctx context.Context, actorID, targetID uuid.UUID, role string) (UserSummary, error) {
	if actorID == targetID {
		return UserSummary{}, ErrCannotModifySelf
	}
	if role != "user" && role != "admin" {
		return UserSummary{}, ErrInvalidRole
	}
	return s.repo.UpdateUserRole(ctx, targetID, role)
}

func (s *Service) UpdateUserStatus(ctx context.Context, actorID, targetID uuid.UUID, isActive bool) (UserSummary, error) {
	if actorID == targetID {
		return UserSummary{}, ErrCannotModifySelf
	}
	return s.repo.UpdateUserStatus(ctx, targetID, isActive)
}

func (s *Service) DeleteUser(ctx context.Context, actorID, targetID uuid.UUID) error {
	if actorID == targetID {
		return ErrCannotModifySelf
	}

	if s.runtime != nil {
		if runtimeIDs, err := s.repo.ListUserRuntimeIDs(ctx, targetID); err == nil {
			for _, rid := range runtimeIDs {
				_ = s.runtime.StopAndRemove(ctx, rid)
			}
		}
	}

	return s.repo.DeleteUserCascade(ctx, targetID)
}
