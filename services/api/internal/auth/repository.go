package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository abstracts persistence for users, sessions, and email OTP codes.
type Repository interface {
	CreateUser(ctx context.Context, name, email, passwordHash, role string) (User, error)
	FindUserByEmail(ctx context.Context, email string) (User, error)
	FindOrCreateUserByEmail(ctx context.Context, name, email string, googleID *string) (User, bool, error)
	CreateSession(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (Session, error)
	FindActiveUserBySessionHash(ctx context.Context, tokenHash string, now time.Time) (User, error)
	RevokeSessionByHash(ctx context.Context, tokenHash string, now time.Time) error
	CreateEmailOTP(ctx context.Context, email, codeHash string, expiresAt time.Time) error
	FindLatestActiveOTP(ctx context.Context, email string, now time.Time) (OTPCode, error)
	IncrementOTPAttempts(ctx context.Context, id uuid.UUID) error
	ConsumeOTP(ctx context.Context, id uuid.UUID, now time.Time) error
}

// PostgresRepository implements Repository using pgxpool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) CreateUser(ctx context.Context, name, email, passwordHash, role string) (User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return User{}, fmt.Errorf("begin create user tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const insertUserQuery = `
		INSERT INTO users (name, email, password_hash, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, email, COALESCE(password_hash, ''), role, is_active, created_at, updated_at
	`

	var u User
	err = tx.QueryRow(ctx, insertUserQuery, name, email, passwordHash, role).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, ErrEmailExists
		}
		return User{}, fmt.Errorf("create user: %w", err)
	}

	const insertWalletQuery = `
		INSERT INTO wallets (user_id, balance_idr)
		VALUES ($1, 0)
	`
	if _, err := tx.Exec(ctx, insertWalletQuery, u.ID); err != nil {
		return User{}, fmt.Errorf("create user wallet: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, fmt.Errorf("commit create user tx: %w", err)
	}

	return u, nil
}

func (r *PostgresRepository) FindUserByEmail(ctx context.Context, email string) (User, error) {
	const query = `
		SELECT id, name, email, COALESCE(password_hash, ''), role, is_active, created_at, updated_at
		FROM users
		WHERE email = $1
	`

	var u User
	err := r.pool.QueryRow(ctx, query, email).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrInvalidCredentials
		}
		return User{}, fmt.Errorf("find user by email: %w", err)
	}

	return u, nil
}

// FindOrCreateUserByEmail finds an existing user by email (linking googleID if provided)
// or atomically creates a new passwordless user + wallet in a single transaction.
func (r *PostgresRepository) FindOrCreateUserByEmail(ctx context.Context, name, email string, googleID *string) (User, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return User{}, false, fmt.Errorf("begin find or create user tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const findQuery = `
		SELECT id, name, email, COALESCE(password_hash, ''), role, is_active, created_at, updated_at
		FROM users
		WHERE email = $1
		FOR UPDATE
	`
	var u User
	err = tx.QueryRow(ctx, findQuery, email).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err == nil {
		if googleID != nil && *googleID != "" {
			_, _ = tx.Exec(ctx, `UPDATE users SET google_id = COALESCE(google_id, $2), updated_at = NOW() WHERE id = $1`, u.ID, *googleID)
		}
		if err := tx.Commit(ctx); err != nil {
			return User{}, false, fmt.Errorf("commit existing user tx: %w", err)
		}
		return u, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, fmt.Errorf("find user by email: %w", err)
	}

	const insertUserQuery = `
		INSERT INTO users (name, email, password_hash, google_id, role)
		VALUES ($1, $2, NULL, $3, 'user')
		RETURNING id, name, email, COALESCE(password_hash, ''), role, is_active, created_at, updated_at
	`
	err = tx.QueryRow(ctx, insertUserQuery, name, email, googleID).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return User{}, false, fmt.Errorf("insert passwordless user: %w", err)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO wallets (user_id, balance_idr) VALUES ($1, 0)`, u.ID); err != nil {
		return User{}, false, fmt.Errorf("create user wallet: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, false, fmt.Errorf("commit new passwordless user tx: %w", err)
	}

	return u, true, nil
}

func (r *PostgresRepository) CreateSession(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (Session, error) {
	const query = `
		INSERT INTO user_sessions (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
		RETURNING id, user_id, token_hash, expires_at, revoked_at, created_at
	`

	var s Session
	err := r.pool.QueryRow(ctx, query, userID, tokenHash, expiresAt).Scan(
		&s.ID, &s.UserID, &s.TokenHash, &s.ExpiresAt, &s.RevokedAt, &s.CreatedAt,
	)
	if err != nil {
		return Session{}, fmt.Errorf("create session: %w", err)
	}

	return s, nil
}

func (r *PostgresRepository) FindActiveUserBySessionHash(ctx context.Context, tokenHash string, now time.Time) (User, error) {
	const query = `
		SELECT u.id, u.name, u.email, COALESCE(u.password_hash, ''), u.role, u.is_active, u.created_at, u.updated_at
		FROM user_sessions s
		INNER JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > $2
		  AND u.is_active = TRUE
	`

	var u User
	err := r.pool.QueryRow(ctx, query, tokenHash, now).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrInvalidSession
		}
		return User{}, fmt.Errorf("find active session: %w", err)
	}

	return u, nil
}

func (r *PostgresRepository) RevokeSessionByHash(ctx context.Context, tokenHash string, now time.Time) error {
	const query = `
		UPDATE user_sessions
		SET revoked_at = $2
		WHERE token_hash = $1 AND revoked_at IS NULL
	`

	if _, err := r.pool.Exec(ctx, query, tokenHash, now); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (r *PostgresRepository) CreateEmailOTP(ctx context.Context, email, codeHash string, expiresAt time.Time) error {
	const query = `
		INSERT INTO email_otp_codes (email, code_hash, expires_at)
		VALUES ($1, $2, $3)
	`
	if _, err := r.pool.Exec(ctx, query, email, codeHash, expiresAt); err != nil {
		return fmt.Errorf("create email otp: %w", err)
	}
	return nil
}

func (r *PostgresRepository) FindLatestActiveOTP(ctx context.Context, email string, now time.Time) (OTPCode, error) {
	const query = `
		SELECT id, email, code_hash, attempts, expires_at, consumed_at, created_at
		FROM email_otp_codes
		WHERE email = $1
		  AND consumed_at IS NULL
		  AND expires_at > $2
		ORDER BY created_at DESC
		LIMIT 1
	`
	var o OTPCode
	err := r.pool.QueryRow(ctx, query, email, now).Scan(
		&o.ID, &o.Email, &o.CodeHash, &o.Attempts, &o.ExpiresAt, &o.ConsumedAt, &o.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OTPCode{}, ErrInvalidOTP
		}
		return OTPCode{}, fmt.Errorf("find latest active otp: %w", err)
	}
	return o, nil
}

func (r *PostgresRepository) IncrementOTPAttempts(ctx context.Context, id uuid.UUID) error {
	if _, err := r.pool.Exec(ctx, `UPDATE email_otp_codes SET attempts = attempts + 1 WHERE id = $1`, id); err != nil {
		return fmt.Errorf("increment otp attempts: %w", err)
	}
	return nil
}

func (r *PostgresRepository) ConsumeOTP(ctx context.Context, id uuid.UUID, now time.Time) error {
	if _, err := r.pool.Exec(ctx, `UPDATE email_otp_codes SET consumed_at = $2 WHERE id = $1`, id, now); err != nil {
		return fmt.Errorf("consume otp: %w", err)
	}
	return nil
}
