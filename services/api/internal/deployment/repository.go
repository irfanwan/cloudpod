package deployment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository abstracts persistence for deployment templates and user deployments.
type Repository interface {
	ListActiveTemplates(ctx context.Context) ([]Template, error)
	FindActiveTemplateBySlug(ctx context.Context, slug string) (Template, error)
	CountActiveDeploymentsByUser(ctx context.Context, userID uuid.UUID) (int, error)
	CreateDeployment(ctx context.Context, params CreateDeploymentParams) (Deployment, error)
	UpdateDeploymentRuntime(ctx context.Context, id uuid.UUID, runtimeID string, status string, publicPort *int) (Deployment, error)
	UpdateDeploymentStatus(ctx context.Context, id uuid.UUID, status string, stoppedAt *time.Time) (Deployment, error)
	ListDeploymentsByUser(ctx context.Context, userID uuid.UUID) ([]Deployment, error)
	FindDeploymentByIDForUser(ctx context.Context, id, userID uuid.UUID) (Deployment, error)
	FindDeploymentBySubdomain(ctx context.Context, subdomain string) (Deployment, error)
	DeleteDeploymentByIDForUser(ctx context.Context, id, userID uuid.UUID) error
}

// PostgresRepository implements Repository using pgxpool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) ListActiveTemplates(ctx context.Context) ([]Template, error) {
	const query = `
		SELECT id, slug, name, description, image, default_port,
		       cpu_limit::float8, memory_limit_mb, is_active,
		       coming_soon, starting_price_idr, created_at, updated_at
		FROM deployment_templates
		WHERE is_active = TRUE
		ORDER BY coming_soon ASC, name ASC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list active templates: %w", err)
	}
	defer rows.Close()

	templates := make([]Template, 0)
	for rows.Next() {
		var t Template
		if err := rows.Scan(
			&t.ID, &t.Slug, &t.Name, &t.Description, &t.Image, &t.DefaultPort,
			&t.CPULimit, &t.MemoryLimitMB, &t.IsActive,
			&t.ComingSoon, &t.StartingPriceIDR, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan template: %w", err)
		}
		templates = append(templates, t)
	}
	return templates, rows.Err()
}

func (r *PostgresRepository) FindActiveTemplateBySlug(ctx context.Context, slug string) (Template, error) {
	const query = `
		SELECT id, slug, name, description, image, default_port,
		       cpu_limit::float8, memory_limit_mb, is_active,
		       coming_soon, starting_price_idr, created_at, updated_at
		FROM deployment_templates
		WHERE slug = $1 AND is_active = TRUE
	`
	var t Template
	err := r.pool.QueryRow(ctx, query, slug).Scan(
		&t.ID, &t.Slug, &t.Name, &t.Description, &t.Image, &t.DefaultPort,
		&t.CPULimit, &t.MemoryLimitMB, &t.IsActive,
		&t.ComingSoon, &t.StartingPriceIDR, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Template{}, ErrTemplateNotFound
		}
		return Template{}, fmt.Errorf("find template by slug: %w", err)
	}
	return t, nil
}

func (r *PostgresRepository) CountActiveDeploymentsByUser(ctx context.Context, userID uuid.UUID) (int, error) {
	const query = `
		SELECT COUNT(*)
		FROM deployments
		WHERE user_id = $1 AND status IN ('queued', 'creating', 'running')
	`
	var count int
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count active deployments: %w", err)
	}
	return count, nil
}

func (r *PostgresRepository) CreateDeployment(ctx context.Context, params CreateDeploymentParams) (Deployment, error) {
	const query = `
		INSERT INTO deployments (
			user_id, template_id, name, subdomain, status,
			region, plan_slug, plan_name, billing_cycle, price_idr,
			cpu_limit, memory_limit_mb, internal_port, expires_at
		)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id, user_id, template_id, runtime_id, name, COALESCE(subdomain, ''), status,
		          region, plan_slug, plan_name, billing_cycle, price_idr,
		          cpu_limit::float8, memory_limit_mb, internal_port, public_port,
		          expires_at, created_at, updated_at, stopped_at
	`
	var d Deployment
	err := r.pool.QueryRow(
		ctx, query,
		params.UserID, params.TemplateID, params.Name, params.Subdomain, StatusCreating,
		params.Region, params.PlanSlug, params.PlanName, params.BillingCycle, params.PriceIDR,
		params.CPULimit, params.MemoryLimitMB, params.InternalPort, params.ExpiresAt,
	).Scan(
		&d.ID, &d.UserID, &d.TemplateID, &d.RuntimeID, &d.Name, &d.Subdomain, &d.Status,
		&d.Region, &d.PlanSlug, &d.PlanName, &d.BillingCycle, &d.PriceIDR,
		&d.CPULimit, &d.MemoryLimitMB, &d.InternalPort, &d.PublicPort,
		&d.ExpiresAt, &d.CreatedAt, &d.UpdatedAt, &d.StoppedAt,
	)
	if err != nil {
		return Deployment{}, fmt.Errorf("create deployment: %w", err)
	}
	return d, nil
}

func (r *PostgresRepository) UpdateDeploymentRuntime(ctx context.Context, id uuid.UUID, runtimeID string, status string, publicPort *int) (Deployment, error) {
	const query = `
		UPDATE deployments
		SET runtime_id = $2,
		    status = $3,
		    public_port = $4,
		    stopped_at = CASE WHEN $5 THEN NULL ELSE stopped_at END,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, user_id, template_id, runtime_id, name, COALESCE(subdomain, ''), status,
		          region, plan_slug, plan_name, billing_cycle, price_idr,
		          cpu_limit::float8, memory_limit_mb, internal_port, public_port,
		          expires_at, created_at, updated_at, stopped_at
	`
	var d Deployment
	err := r.pool.QueryRow(ctx, query, id, runtimeID, status, publicPort, status == StatusRunning).Scan(
		&d.ID, &d.UserID, &d.TemplateID, &d.RuntimeID, &d.Name, &d.Subdomain, &d.Status,
		&d.Region, &d.PlanSlug, &d.PlanName, &d.BillingCycle, &d.PriceIDR,
		&d.CPULimit, &d.MemoryLimitMB, &d.InternalPort, &d.PublicPort,
		&d.ExpiresAt, &d.CreatedAt, &d.UpdatedAt, &d.StoppedAt,
	)
	if err != nil {
		return Deployment{}, fmt.Errorf("update deployment runtime: %w", err)
	}
	return d, nil
}

func (r *PostgresRepository) UpdateDeploymentStatus(ctx context.Context, id uuid.UUID, status string, stoppedAt *time.Time) (Deployment, error) {
	const query = `
		UPDATE deployments
		SET status = $2,
		    stopped_at = COALESCE($3, stopped_at),
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, user_id, template_id, runtime_id, name, COALESCE(subdomain, ''), status,
		          region, plan_slug, plan_name, billing_cycle, price_idr,
		          cpu_limit::float8, memory_limit_mb, internal_port, public_port,
		          expires_at, created_at, updated_at, stopped_at
	`
	var d Deployment
	err := r.pool.QueryRow(ctx, query, id, status, stoppedAt).Scan(
		&d.ID, &d.UserID, &d.TemplateID, &d.RuntimeID, &d.Name, &d.Subdomain, &d.Status,
		&d.Region, &d.PlanSlug, &d.PlanName, &d.BillingCycle, &d.PriceIDR,
		&d.CPULimit, &d.MemoryLimitMB, &d.InternalPort, &d.PublicPort,
		&d.ExpiresAt, &d.CreatedAt, &d.UpdatedAt, &d.StoppedAt,
	)
	if err != nil {
		return Deployment{}, fmt.Errorf("update deployment status: %w", err)
	}
	return d, nil
}

func (r *PostgresRepository) ListDeploymentsByUser(ctx context.Context, userID uuid.UUID) ([]Deployment, error) {
	const query = `
		SELECT d.id, d.user_id, d.template_id, t.slug, t.name,
		       d.runtime_id, d.name, COALESCE(d.subdomain, ''), d.status,
		       d.region, d.plan_slug, d.plan_name, d.billing_cycle, d.price_idr,
		       d.cpu_limit::float8, d.memory_limit_mb, d.internal_port, d.public_port,
		       d.expires_at, d.created_at, d.updated_at, d.stopped_at
		FROM deployments d
		INNER JOIN deployment_templates t ON t.id = d.template_id
		WHERE d.user_id = $1
		ORDER BY d.created_at DESC
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list deployments by user: %w", err)
	}
	defer rows.Close()

	list := make([]Deployment, 0)
	for rows.Next() {
		var d Deployment
		if err := rows.Scan(
			&d.ID, &d.UserID, &d.TemplateID, &d.TemplateSlug, &d.TemplateName,
			&d.RuntimeID, &d.Name, &d.Subdomain, &d.Status,
			&d.Region, &d.PlanSlug, &d.PlanName, &d.BillingCycle, &d.PriceIDR,
			&d.CPULimit, &d.MemoryLimitMB, &d.InternalPort, &d.PublicPort,
			&d.ExpiresAt, &d.CreatedAt, &d.UpdatedAt, &d.StoppedAt,
		); err != nil {
			return nil, fmt.Errorf("scan deployment: %w", err)
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func (r *PostgresRepository) FindDeploymentByIDForUser(ctx context.Context, id, userID uuid.UUID) (Deployment, error) {
	const query = `
		SELECT d.id, d.user_id, d.template_id, t.slug, t.name,
		       d.runtime_id, d.name, COALESCE(d.subdomain, ''), d.status,
		       d.region, d.plan_slug, d.plan_name, d.billing_cycle, d.price_idr,
		       d.cpu_limit::float8, d.memory_limit_mb, d.internal_port, d.public_port,
		       d.expires_at, d.created_at, d.updated_at, d.stopped_at
		FROM deployments d
		INNER JOIN deployment_templates t ON t.id = d.template_id
		WHERE d.id = $1 AND d.user_id = $2
	`
	var d Deployment
	err := r.pool.QueryRow(ctx, query, id, userID).Scan(
		&d.ID, &d.UserID, &d.TemplateID, &d.TemplateSlug, &d.TemplateName,
		&d.RuntimeID, &d.Name, &d.Subdomain, &d.Status,
		&d.Region, &d.PlanSlug, &d.PlanName, &d.BillingCycle, &d.PriceIDR,
		&d.CPULimit, &d.MemoryLimitMB, &d.InternalPort, &d.PublicPort,
		&d.ExpiresAt, &d.CreatedAt, &d.UpdatedAt, &d.StoppedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Deployment{}, ErrDeploymentNotFound
		}
		return Deployment{}, fmt.Errorf("find deployment by id for user: %w", err)
	}
	return d, nil
}

func (r *PostgresRepository) FindDeploymentBySubdomain(ctx context.Context, subdomain string) (Deployment, error) {
	const query = `
		SELECT d.id, d.user_id, d.template_id, t.slug, t.name,
		       d.runtime_id, d.name, COALESCE(d.subdomain, ''), d.status,
		       d.region, d.plan_slug, d.plan_name, d.billing_cycle, d.price_idr,
		       d.cpu_limit::float8, d.memory_limit_mb, d.internal_port, d.public_port,
		       d.expires_at, d.created_at, d.updated_at, d.stopped_at
		FROM deployments d
		INNER JOIN deployment_templates t ON t.id = d.template_id
		WHERE d.subdomain = $1
	`
	var d Deployment
	err := r.pool.QueryRow(ctx, query, subdomain).Scan(
		&d.ID, &d.UserID, &d.TemplateID, &d.TemplateSlug, &d.TemplateName,
		&d.RuntimeID, &d.Name, &d.Subdomain, &d.Status,
		&d.Region, &d.PlanSlug, &d.PlanName, &d.BillingCycle, &d.PriceIDR,
		&d.CPULimit, &d.MemoryLimitMB, &d.InternalPort, &d.PublicPort,
		&d.ExpiresAt, &d.CreatedAt, &d.UpdatedAt, &d.StoppedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Deployment{}, ErrDeploymentNotFound
		}
		return Deployment{}, fmt.Errorf("find deployment by subdomain: %w", err)
	}
	return d, nil
}

func (r *PostgresRepository) DeleteDeploymentByIDForUser(ctx context.Context, id, userID uuid.UUID) error {
	const query = `
		DELETE FROM deployments
		WHERE id = $1 AND user_id = $2
	`
	tag, err := r.pool.Exec(ctx, query, id, userID)
	if err != nil {
		return fmt.Errorf("delete deployment: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDeploymentNotFound
	}
	return nil
}
