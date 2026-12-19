package deployment

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	StatusQueued   = "queued"
	StatusCreating = "creating"
	StatusStarting = "starting"
	StatusRunning  = "running"
	StatusStopped  = "stopped"
	StatusFailed   = "failed"

	MaxActiveDeploymentsPerUser = 3
	DefaultRegionCode           = "id-jakarta"
	DefaultPlanSlug             = "starter"
	BillingCycleMonthly         = "monthly"
	BillingCycleYearly          = "yearly"
)

var (
	ErrTemplateNotFound    = errors.New("deployment template not found or inactive")
	ErrTemplateComingSoon  = errors.New("this application template is coming soon and not yet available")
	ErrDeploymentNotFound   = errors.New("deployment not found")
	ErrDeploymentActive     = errors.New("stop the running container before deleting this deployment")
	ErrDeploymentNotStopped = errors.New("only stopped deployments can be started")
	ErrDeploymentExpired    = errors.New("this deployment subscription has expired")
	ErrInvalidName          = errors.New("deployment name must be 2-60 characters (letters, numbers, spaces, dash, underscore)")
	ErrInvalidPlan         = errors.New("selected deployment plan is not valid")
	ErrInvalidRegion       = errors.New("selected region is not available")
	ErrInvalidBillingCycle = errors.New("billing cycle must be monthly or yearly")
	ErrInsufficientBalance = errors.New("insufficient wallet balance for this deployment plan")
	ErrQuotaExceeded       = errors.New("active deployment limit reached (max 3 per user)")
	ErrRuntimeUnavailable  = errors.New("container runtime is unavailable")
	ErrRuntimeFailed       = errors.New("container runtime operation failed")
)

// Plan defines a server-enforced resource tier and monthly/yearly price in IDR.
type Plan struct {
	Slug           string  `json:"slug"`
	Name           string  `json:"name"`
	Description    string  `json:"description"`
	CPULimit       float64 `json:"cpu_limit"`
	MemoryLimitMB  int     `json:"memory_limit_mb"`
	PriceIDR       int64   `json:"price_idr"`
	YearlyPriceIDR int64   `json:"yearly_price_idr"`
	BillingCycle   string  `json:"billing_cycle"`
}

// Region defines a deployment region option.
type Region struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	CountryCode string `json:"country_code"`
	Available   bool   `json:"available"`
}

// AvailablePlans returns the server-enforced container resource tiers.
func AvailablePlans() []Plan {
	return []Plan{
		{
			Slug:           "starter",
			Name:           "Starter",
			Description:    "Ideal for lightweight workflows and personal automation",
			CPULimit:       1.0,
			MemoryLimitMB:  1024,
			PriceIDR:       10000,
			YearlyPriceIDR: 100000,
			BillingCycle:   BillingCycleMonthly,
		},
		{
			Slug:           "standard",
			Name:           "Standard",
			Description:    "Balanced CPU and memory for production workflows",
			CPULimit:       1.5,
			MemoryLimitMB:  1536,
			PriceIDR:       25000,
			YearlyPriceIDR: 250000,
			BillingCycle:   BillingCycleMonthly,
		},
		{
			Slug:           "pro",
			Name:           "Pro",
			Description:    "Higher performance for concurrent executions",
			CPULimit:       2.0,
			MemoryLimitMB:  2048,
			PriceIDR:       50000,
			YearlyPriceIDR: 500000,
			BillingCycle:   BillingCycleMonthly,
		},
	}
}

// AvailableRegions returns the deployment region catalog.
func AvailableRegions() []Region {
	return []Region{
		{
			Code:        "id-jakarta",
			Name:        "Jakarta",
			CountryCode: "ID",
			Available:   true,
		},
		{
			Code:        "sg-singapore",
			Name:        "Singapore",
			CountryCode: "SG",
			Available:   false,
		},
	}
}

func findPlanBySlug(slug string) (Plan, bool) {
	for _, p := range AvailablePlans() {
		if p.Slug == slug {
			return p, true
		}
	}
	return Plan{}, false
}

func findRegionByCode(code string) (Region, bool) {
	for _, r := range AvailableRegions() {
		if r.Code == code {
			return r, true
		}
	}
	return Region{}, false
}

// Template represents an admin-approved container template allowlist entry.
type Template struct {
	ID               uuid.UUID `json:"id"`
	Slug             string    `json:"slug"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	Image            string    `json:"image"`
	DefaultPort      *int      `json:"default_port,omitempty"`
	CPULimit         float64   `json:"cpu_limit"`
	MemoryLimitMB    int       `json:"memory_limit_mb"`
	IsActive         bool      `json:"is_active"`
	ComingSoon       bool      `json:"coming_soon"`
	StartingPriceIDR int64     `json:"starting_price_idr"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Deployment represents a user-owned container deployment record.
type Deployment struct {
	ID            uuid.UUID  `json:"id"`
	UserID        uuid.UUID  `json:"user_id"`
	TemplateID    uuid.UUID  `json:"template_id"`
	TemplateSlug  string     `json:"template_slug,omitempty"`
	TemplateName  string     `json:"template_name,omitempty"`
	RuntimeID     *string    `json:"runtime_id,omitempty"`
	Name          string     `json:"name"`
	Subdomain     string     `json:"subdomain,omitempty"`
	Status        string     `json:"status"`
	Region        string     `json:"region"`
	PlanSlug      string     `json:"plan_slug"`
	PlanName      string     `json:"plan_name"`
	BillingCycle  string     `json:"billing_cycle"`
	PriceIDR      int64      `json:"price_idr"`
	CPULimit      float64    `json:"cpu_limit"`
	MemoryLimitMB int        `json:"memory_limit_mb"`
	InternalPort  *int       `json:"internal_port,omitempty"`
	PublicPort    *int       `json:"public_port,omitempty"`
	AccessURL     string     `json:"access_url,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	StoppedAt     *time.Time `json:"stopped_at,omitempty"`
}

// CreateDeploymentInput is the payload for POST /api/v1/deployments.
type CreateDeploymentInput struct {
	TemplateSlug string `json:"template_slug"`
	Name         string `json:"name"`
	PlanSlug     string `json:"plan_slug"`
	Region       string `json:"region"`
	BillingCycle string `json:"billing_cycle"`
}

// CreateDeploymentParams holds server-validated fields persisted when inserting a deployment.
type CreateDeploymentParams struct {
	UserID        uuid.UUID
	TemplateID    uuid.UUID
	Name          string
	Subdomain     string
	Region        string
	PlanSlug      string
	PlanName      string
	BillingCycle  string
	PriceIDR      int64
	CPULimit      float64
	MemoryLimitMB int
	InternalPort  *int
	ExpiresAt     time.Time
}

// RuntimeCreateSpec carries server-validated parameters to the container runtime.
type RuntimeCreateSpec struct {
	DeploymentID  uuid.UUID
	UserID        uuid.UUID
	Image         string
	InternalPort  int
	CPULimit      float64
	MemoryLimitMB int
	HostIP        string
	Env           []string
}

// RuntimeInfo reports actual container state from Docker Engine.
type RuntimeInfo struct {
	RuntimeID  string
	Status     string // running, stopped, failed
	PublicPort int
}

// ContainerRuntime abstracts Docker Engine so business logic can be unit-tested safely.
type ContainerRuntime interface {
	CreateAndStart(ctx context.Context, spec RuntimeCreateSpec) (RuntimeInfo, error)
	Start(ctx context.Context, runtimeID string, internalPort int) (RuntimeInfo, error)
	Stop(ctx context.Context, runtimeID string) error
	Inspect(ctx context.Context, runtimeID string, internalPort int) (RuntimeInfo, error)
	StopAndRemove(ctx context.Context, runtimeID string) error
}
