package marketplace

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository abstracts persistence for AI products and usage history.
type Repository interface {
	ListActiveProducts(ctx context.Context) ([]Product, error)
	FindActiveProductBySlug(ctx context.Context, slug string) (Product, error)
	CreateUsage(ctx context.Context, userID, productID uuid.UUID, status string, units, chargedIDR int64, providerReqID *string) (Usage, error)
	ListUsagesByUser(ctx context.Context, userID uuid.UUID, limit int) ([]Usage, error)
	CreateChatSession(ctx context.Context, userID, productID uuid.UUID, title string) (ChatSession, error)
	ListChatSessionsByUser(ctx context.Context, userID uuid.UUID, limit int) ([]ChatSession, error)
	FindChatSessionByIDForUser(ctx context.Context, sessionID, userID uuid.UUID) (ChatSession, error)
	UpdateChatSessionProductAndTouch(ctx context.Context, sessionID, productID uuid.UUID) error
	DeleteChatSessionByIDForUser(ctx context.Context, sessionID, userID uuid.UUID) error
	CreateChatMessage(ctx context.Context, sessionID uuid.UUID, role, content string, chargedIDR int64) (ChatMessage, error)
	ListChatMessagesBySession(ctx context.Context, sessionID uuid.UUID, limit int) ([]ChatMessage, error)
	CreateAPIKey(ctx context.Context, userID uuid.UUID, name, keyPrefix, keyHash string) (APIKey, error)
	ListAPIKeysByUser(ctx context.Context, userID uuid.UUID) ([]APIKey, error)
	FindAPIKeyByHash(ctx context.Context, keyHash string) (APIKey, error)
	TouchAPIKeyLastUsed(ctx context.Context, keyID uuid.UUID) error
	DeleteAPIKeyByIDForUser(ctx context.Context, keyID, userID uuid.UUID) error
}

// PostgresRepository implements Repository using pgxpool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) ListActiveProducts(ctx context.Context) ([]Product, error) {
	const query = `
		SELECT id, slug, name, description, provider, model, COALESCE(price_per_unit_idr, 0), is_active, created_at, updated_at
		FROM ai_products
		WHERE is_active = TRUE
		ORDER BY COALESCE(price_per_unit_idr, 0) ASC, name ASC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list active ai products: %w", err)
	}
	defer rows.Close()

	products := make([]Product, 0)
	for rows.Next() {
		var p Product
		if err := rows.Scan(
			&p.ID, &p.Slug, &p.Name, &p.Description, &p.Provider, &p.Model,
			&p.PricePerUnitIDR, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan ai product: %w", err)
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

func (r *PostgresRepository) FindActiveProductBySlug(ctx context.Context, slug string) (Product, error) {
	const query = `
		SELECT id, slug, name, description, provider, model, COALESCE(price_per_unit_idr, 0), is_active, created_at, updated_at
		FROM ai_products
		WHERE slug = $1 AND is_active = TRUE
	`
	var p Product
	err := r.pool.QueryRow(ctx, query, slug).Scan(
		&p.ID, &p.Slug, &p.Name, &p.Description, &p.Provider, &p.Model,
		&p.PricePerUnitIDR, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Product{}, ErrProductNotFound
		}
		return Product{}, fmt.Errorf("find ai product by slug: %w", err)
	}
	return p, nil
}

func (r *PostgresRepository) CreateUsage(ctx context.Context, userID, productID uuid.UUID, status string, units, chargedIDR int64, providerReqID *string) (Usage, error) {
	const query = `
		INSERT INTO ai_usages (user_id, product_id, status, units, charged_amount_idr, provider_request_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id, product_id, status, COALESCE(units, 0), COALESCE(charged_amount_idr, 0), provider_request_id, created_at
	`
	var u Usage
	err := r.pool.QueryRow(ctx, query, userID, productID, status, units, chargedIDR, providerReqID).Scan(
		&u.ID, &u.UserID, &u.ProductID, &u.Status, &u.Units, &u.ChargedAmountIDR, &u.ProviderRequestID, &u.CreatedAt,
	)
	if err != nil {
		return Usage{}, fmt.Errorf("create ai usage: %w", err)
	}
	return u, nil
}

func (r *PostgresRepository) ListUsagesByUser(ctx context.Context, userID uuid.UUID, limit int) ([]Usage, error) {
	const query = `
		SELECT u.id, u.user_id, u.product_id, p.slug, p.name,
		       u.status, COALESCE(u.units, 0), COALESCE(u.charged_amount_idr, 0),
		       u.provider_request_id, u.created_at
		FROM ai_usages u
		INNER JOIN ai_products p ON p.id = u.product_id
		WHERE u.user_id = $1
		ORDER BY u.created_at DESC
		LIMIT $2
	`
	rows, err := r.pool.Query(ctx, query, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list ai usages: %w", err)
	}
	defer rows.Close()

	list := make([]Usage, 0)
	for rows.Next() {
		var u Usage
		if err := rows.Scan(
			&u.ID, &u.UserID, &u.ProductID, &u.ProductSlug, &u.ProductName,
			&u.Status, &u.Units, &u.ChargedAmountIDR, &u.ProviderRequestID, &u.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan ai usage: %w", err)
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

func (r *PostgresRepository) CreateChatSession(ctx context.Context, userID, productID uuid.UUID, title string) (ChatSession, error) {
	const query = `
		INSERT INTO ai_chat_sessions (user_id, product_id, title)
		VALUES ($1, $2, $3)
		RETURNING id, user_id, product_id, title, created_at, updated_at
	`
	var s ChatSession
	if err := r.pool.QueryRow(ctx, query, userID, productID, title).Scan(
		&s.ID, &s.UserID, &s.ProductID, &s.Title, &s.CreatedAt, &s.UpdatedAt,
	); err != nil {
		return ChatSession{}, fmt.Errorf("create chat session: %w", err)
	}
	return s, nil
}

func (r *PostgresRepository) ListChatSessionsByUser(ctx context.Context, userID uuid.UUID, limit int) ([]ChatSession, error) {
	const query = `
		SELECT s.id, s.user_id, s.product_id, p.slug, p.name, s.title, s.created_at, s.updated_at
		FROM ai_chat_sessions s
		INNER JOIN ai_products p ON p.id = s.product_id
		WHERE s.user_id = $1
		ORDER BY s.updated_at DESC
		LIMIT $2
	`
	rows, err := r.pool.Query(ctx, query, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list chat sessions: %w", err)
	}
	defer rows.Close()

	list := make([]ChatSession, 0)
	for rows.Next() {
		var s ChatSession
		if err := rows.Scan(
			&s.ID, &s.UserID, &s.ProductID, &s.ProductSlug, &s.ProductName,
			&s.Title, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan chat session: %w", err)
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func (r *PostgresRepository) FindChatSessionByIDForUser(ctx context.Context, sessionID, userID uuid.UUID) (ChatSession, error) {
	const query = `
		SELECT s.id, s.user_id, s.product_id, p.slug, p.name, s.title, s.created_at, s.updated_at
		FROM ai_chat_sessions s
		INNER JOIN ai_products p ON p.id = s.product_id
		WHERE s.id = $1 AND s.user_id = $2
	`
	var s ChatSession
	err := r.pool.QueryRow(ctx, query, sessionID, userID).Scan(
		&s.ID, &s.UserID, &s.ProductID, &s.ProductSlug, &s.ProductName,
		&s.Title, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ChatSession{}, ErrChatSessionNotFound
		}
		return ChatSession{}, fmt.Errorf("find chat session: %w", err)
	}
	return s, nil
}

func (r *PostgresRepository) UpdateChatSessionProductAndTouch(ctx context.Context, sessionID, productID uuid.UUID) error {
	const query = `
		UPDATE ai_chat_sessions
		SET product_id = $2, updated_at = NOW()
		WHERE id = $1
	`
	if _, err := r.pool.Exec(ctx, query, sessionID, productID); err != nil {
		return fmt.Errorf("touch chat session: %w", err)
	}
	return nil
}

func (r *PostgresRepository) DeleteChatSessionByIDForUser(ctx context.Context, sessionID, userID uuid.UUID) error {
	const query = `
		DELETE FROM ai_chat_sessions
		WHERE id = $1 AND user_id = $2
	`
	tag, err := r.pool.Exec(ctx, query, sessionID, userID)
	if err != nil {
		return fmt.Errorf("delete chat session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrChatSessionNotFound
	}
	return nil
}

func (r *PostgresRepository) CreateChatMessage(ctx context.Context, sessionID uuid.UUID, role, content string, chargedIDR int64) (ChatMessage, error) {
	const query = `
		INSERT INTO ai_chat_messages (session_id, role, content, charged_amount_idr)
		VALUES ($1, $2, $3, $4)
		RETURNING id, session_id, role, content, charged_amount_idr, created_at
	`
	var m ChatMessage
	if err := r.pool.QueryRow(ctx, query, sessionID, role, content, chargedIDR).Scan(
		&m.ID, &m.SessionID, &m.Role, &m.Content, &m.ChargedAmountIDR, &m.CreatedAt,
	); err != nil {
		return ChatMessage{}, fmt.Errorf("create chat message: %w", err)
	}
	return m, nil
}

func (r *PostgresRepository) ListChatMessagesBySession(ctx context.Context, sessionID uuid.UUID, limit int) ([]ChatMessage, error) {
	const query = `
		SELECT id, session_id, role, content, charged_amount_idr, created_at
		FROM ai_chat_messages
		WHERE session_id = $1
		ORDER BY created_at ASC
		LIMIT $2
	`
	rows, err := r.pool.Query(ctx, query, sessionID, limit)
	if err != nil {
		return nil, fmt.Errorf("list chat messages: %w", err)
	}
	defer rows.Close()

	list := make([]ChatMessage, 0)
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(
			&m.ID, &m.SessionID, &m.Role, &m.Content, &m.ChargedAmountIDR, &m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan chat message: %w", err)
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (r *PostgresRepository) CreateAPIKey(ctx context.Context, userID uuid.UUID, name, keyPrefix, keyHash string) (APIKey, error) {
	const query = `
		INSERT INTO ai_api_keys (user_id, name, key_prefix, key_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id, user_id, name, key_prefix, last_used_at, created_at
	`
	var k APIKey
	if err := r.pool.QueryRow(ctx, query, userID, name, keyPrefix, keyHash).Scan(
		&k.ID, &k.UserID, &k.Name, &k.KeyPrefix, &k.LastUsedAt, &k.CreatedAt,
	); err != nil {
		return APIKey{}, fmt.Errorf("create api key: %w", err)
	}
	return k, nil
}

func (r *PostgresRepository) ListAPIKeysByUser(ctx context.Context, userID uuid.UUID) ([]APIKey, error) {
	const query = `
		SELECT id, user_id, name, key_prefix, last_used_at, created_at
		FROM ai_api_keys
		WHERE user_id = $1
		ORDER BY created_at DESC
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer rows.Close()

	list := make([]APIKey, 0)
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(
			&k.ID, &k.UserID, &k.Name, &k.KeyPrefix, &k.LastUsedAt, &k.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan api key: %w", err)
		}
		list = append(list, k)
	}
	return list, rows.Err()
}

func (r *PostgresRepository) FindAPIKeyByHash(ctx context.Context, keyHash string) (APIKey, error) {
	const query = `
		SELECT id, user_id, name, key_prefix, last_used_at, created_at
		FROM ai_api_keys
		WHERE key_hash = $1
	`
	var k APIKey
	err := r.pool.QueryRow(ctx, query, keyHash).Scan(
		&k.ID, &k.UserID, &k.Name, &k.KeyPrefix, &k.LastUsedAt, &k.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return APIKey{}, ErrInvalidAPIKey
		}
		return APIKey{}, fmt.Errorf("find api key by hash: %w", err)
	}
	return k, nil
}

func (r *PostgresRepository) TouchAPIKeyLastUsed(ctx context.Context, keyID uuid.UUID) error {
	const query = `UPDATE ai_api_keys SET last_used_at = NOW() WHERE id = $1`
	if _, err := r.pool.Exec(ctx, query, keyID); err != nil {
		return fmt.Errorf("touch api key: %w", err)
	}
	return nil
}

func (r *PostgresRepository) DeleteAPIKeyByIDForUser(ctx context.Context, keyID, userID uuid.UUID) error {
	const query = `DELETE FROM ai_api_keys WHERE id = $1 AND user_id = $2`
	tag, err := r.pool.Exec(ctx, query, keyID, userID)
	if err != nil {
		return fmt.Errorf("delete api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAPIKeyNotFound
	}
	return nil
}
