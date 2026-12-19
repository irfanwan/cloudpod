package deployment

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"clouddeck/api/internal/wallet"
)

var (
	validNamePattern  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9 _-]{1,59}$`)
	nonSlugPattern    = regexp.MustCompile(`[^a-z0-9]+`)
)

// WalletBiller abstracts atomic wallet debit and refund for paid deployments.
type WalletBiller interface {
	Debit(ctx context.Context, input wallet.LedgerMutationInput) (wallet.LedgerMutationResult, error)
	Credit(ctx context.Context, input wallet.LedgerMutationInput) (wallet.LedgerMutationResult, error)
}

// CatalogCache abstracts optional Redis JSON caching for read-heavy template catalog queries.
type CatalogCache interface {
	GetJSON(ctx context.Context, key string, dst any) bool
	SetJSON(ctx context.Context, key string, val any, ttl time.Duration)
}

// Service orchestrates template allowlist validation, billing, quota enforcement, and Docker lifecycle.
type Service struct {
	repo       Repository
	runtime    ContainerRuntime
	wallet     WalletBiller
	cache      CatalogCache
	publicHost string
	probeHost  string
	baseDomain string
	nowFn      func() time.Time
	probeFn    func(accessURL string) bool
}

func NewService(repo Repository, runtime ContainerRuntime, walletSvc WalletBiller) *Service {
	var probe func(string) bool
	if _, ok := runtime.(*DockerRuntime); ok {
		probe = defaultHTTPReadinessProbe
	}
	return &Service{
		repo:    repo,
		runtime: runtime,
		wallet:  walletSvc,
		nowFn:   func() time.Time { return time.Now().UTC() },
		probeFn: probe,
	}
}

func defaultHTTPReadinessProbe(accessURL string) bool {
	client := &http.Client{
		Timeout: 800 * time.Millisecond,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get(accessURL)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 400
}

func (s *Service) SetPublicHost(host string) {
	s.publicHost = strings.TrimSpace(host)
}

func (s *Service) SetProbeHost(host string) {
	s.probeHost = strings.TrimSpace(host)
}

func (s *Service) SetBaseDomain(domain string) {
	s.baseDomain = NormalizeBaseDomain(domain)
}

func (s *Service) BaseDomain() string {
	return s.baseDomain
}

// NormalizeBaseDomain cleans a configured domain name (e.g. "cloudpod.my.id") and
// returns "" for non-domain values like ":80" or "localhost".
func NormalizeBaseDomain(domain string) string {
	d := strings.TrimSpace(strings.ToLower(domain))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	d = strings.TrimSuffix(d, "/")
	if d == "" || strings.HasPrefix(d, ":") || d == "localhost" {
		return ""
	}
	return d
}

func generateSubdomain(name string) string {
	slug := nonSlugPattern.ReplaceAllString(strings.ToLower(name), "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "app"
	}
	if len(slug) > 24 {
		slug = strings.TrimRight(slug[:24], "-")
	}
	if slug == "" {
		slug = "app"
	}
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:4]
	return slug + "-" + suffix
}

func (s *Service) SetCache(c CatalogCache) {
	s.cache = c
}

const templatesCacheKey = "catalog:deployment_templates:v1"

func (s *Service) ListTemplates(ctx context.Context) ([]Template, error) {
	if s.cache != nil {
		var cached []Template
		if s.cache.GetJSON(ctx, templatesCacheKey, &cached) && len(cached) > 0 {
			return cached, nil
		}
	}
	templates, err := s.repo.ListActiveTemplates(ctx)
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.SetJSON(ctx, templatesCacheKey, templates, 5*time.Minute)
	}
	return templates, nil
}

func (s *Service) ListPlans() []Plan {
	return AvailablePlans()
}

func (s *Service) ListRegions() []Region {
	return AvailableRegions()
}

func (s *Service) CreateDeployment(ctx context.Context, userID uuid.UUID, input CreateDeploymentInput) (Deployment, error) {
	if s.runtime == nil {
		return Deployment{}, ErrRuntimeUnavailable
	}

	name := strings.TrimSpace(input.Name)
	if !validNamePattern.MatchString(name) {
		return Deployment{}, ErrInvalidName
	}

	slug := strings.TrimSpace(input.TemplateSlug)
	tmpl, err := s.repo.FindActiveTemplateBySlug(ctx, slug)
	if err != nil {
		return Deployment{}, err
	}
	if tmpl.ComingSoon {
		return Deployment{}, ErrTemplateComingSoon
	}

	planSlug := strings.TrimSpace(strings.ToLower(input.PlanSlug))
	if planSlug == "" {
		planSlug = DefaultPlanSlug
	}
	plan, ok := findPlanBySlug(planSlug)
	if !ok {
		return Deployment{}, ErrInvalidPlan
	}

	regionCode := strings.TrimSpace(strings.ToLower(input.Region))
	if regionCode == "" {
		regionCode = DefaultRegionCode
	}
	region, ok := findRegionByCode(regionCode)
	if !ok || !region.Available {
		return Deployment{}, ErrInvalidRegion
	}

	billingCycle := strings.TrimSpace(strings.ToLower(input.BillingCycle))
	if billingCycle == "" {
		billingCycle = BillingCycleMonthly
	}
	var chargeAmount int64
	var billingLabel string
	var expiresAt time.Time
	switch billingCycle {
	case BillingCycleMonthly:
		chargeAmount = plan.PriceIDR
		billingLabel = "Monthly"
		expiresAt = s.nowFn().AddDate(0, 0, 30)
	case BillingCycleYearly:
		chargeAmount = plan.YearlyPriceIDR
		billingLabel = "Yearly"
		expiresAt = s.nowFn().AddDate(1, 0, 0)
	default:
		return Deployment{}, ErrInvalidBillingCycle
	}

	activeCount, err := s.repo.CountActiveDeploymentsByUser(ctx, userID)
	if err != nil {
		return Deployment{}, err
	}
	if activeCount >= MaxActiveDeploymentsPerUser {
		return Deployment{}, ErrQuotaExceeded
	}

	// Atomically debit wallet before provisioning the container.
	chargeRef := "deploy:" + uuid.NewString()
	charged := false
	if chargeAmount > 0 && s.wallet != nil {
		chargeDesc := fmt.Sprintf("Container deployment: %s (%s - %s %s)", name, tmpl.Name, plan.Name, billingLabel)
		_, err := s.wallet.Debit(ctx, wallet.LedgerMutationInput{
			UserID:      userID,
			Type:        wallet.TxTypePurchase,
			AmountIDR:   chargeAmount,
			Reference:   chargeRef,
			Description: &chargeDesc,
		})
		if err != nil {
			if errors.Is(err, wallet.ErrInsufficientBalance) {
				return Deployment{}, ErrInsufficientBalance
			}
			return Deployment{}, fmt.Errorf("debit deployment fee: %w", err)
		}
		charged = true
	}

	refundOnFailure := func() {
		if !charged || s.wallet == nil {
			return
		}
		refundDesc := fmt.Sprintf("Refund for failed deployment: %s (%s)", name, tmpl.Name)
		_, _ = s.wallet.Credit(context.Background(), wallet.LedgerMutationInput{
			UserID:      userID,
			Type:        wallet.TxTypeRefund,
			AmountIDR:   chargeAmount,
			Reference:   chargeRef + ":refund",
			Description: &refundDesc,
		})
	}

	subdomain := generateSubdomain(name)

	dep, err := s.repo.CreateDeployment(ctx, CreateDeploymentParams{
		UserID:        userID,
		TemplateID:    tmpl.ID,
		Name:          name,
		Subdomain:     subdomain,
		Region:        region.Code,
		PlanSlug:      plan.Slug,
		PlanName:      plan.Name,
		BillingCycle:  billingCycle,
		PriceIDR:      chargeAmount,
		CPULimit:      plan.CPULimit,
		MemoryLimitMB: plan.MemoryLimitMB,
		InternalPort:  tmpl.DefaultPort,
		ExpiresAt:     expiresAt,
	})
	if err != nil {
		refundOnFailure()
		return Deployment{}, err
	}

	internalPort := 80
	if tmpl.DefaultPort != nil && *tmpl.DefaultPort > 0 {
		internalPort = *tmpl.DefaultPort
	}

	var env []string
	if tmpl.Slug == "n8n" {
		env = []string{
			"N8N_SECURE_COOKIE=false",
			"N8N_DIAGNOSTICS_ENABLED=false",
			"N8N_PERSONALIZATION_ENABLED=false",
			"GENERIC_TIMEZONE=Asia/Jakarta",
			"N8N_PROXY_HOPS=1",
		}
		if s.baseDomain != "" && dep.Subdomain != "" {
			fqdn := dep.Subdomain + "." + s.baseDomain
			env = append(env,
				"N8N_HOST="+fqdn,
				"N8N_PROTOCOL=https",
				"WEBHOOK_URL=https://"+fqdn+"/",
				"N8N_EDITOR_BASE_URL=https://"+fqdn+"/",
			)
		}
	}

	hostIP := "127.0.0.1"
	if s.publicHost != "" && s.publicHost != "127.0.0.1" && s.publicHost != "localhost" {
		hostIP = "0.0.0.0"
	}

	info, err := s.runtime.CreateAndStart(ctx, RuntimeCreateSpec{
		DeploymentID:  dep.ID,
		UserID:        userID,
		Image:         tmpl.Image,
		InternalPort:  internalPort,
		CPULimit:      plan.CPULimit,
		MemoryLimitMB: plan.MemoryLimitMB,
		HostIP:        hostIP,
		Env:           env,
	})
	if err != nil {
		_, _ = s.repo.UpdateDeploymentStatus(ctx, dep.ID, StatusFailed, nil)
		refundOnFailure()
		return Deployment{}, err
	}

	var pubPortPtr *int
	if info.PublicPort > 0 {
		p := info.PublicPort
		pubPortPtr = &p
	}

	updated, err := s.repo.UpdateDeploymentRuntime(ctx, dep.ID, info.RuntimeID, info.Status, pubPortPtr)
	if err != nil {
		return Deployment{}, err
	}
	updated.TemplateSlug = tmpl.Slug
	updated.TemplateName = tmpl.Name
	s.enrichAccessURL(&updated)
	return updated, nil
}

func (s *Service) ListDeployments(ctx context.Context, userID uuid.UUID) ([]Deployment, error) {
	list, err := s.repo.ListDeploymentsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	for i := range list {
		s.syncRuntimeState(ctx, &list[i])
		s.enrichAccessURL(&list[i])
	}
	return list, nil
}

func (s *Service) GetDeployment(ctx context.Context, userID, deploymentID uuid.UUID) (Deployment, error) {
	dep, err := s.repo.FindDeploymentByIDForUser(ctx, deploymentID, userID)
	if err != nil {
		return Deployment{}, err
	}
	s.syncRuntimeState(ctx, &dep)
	s.enrichAccessURL(&dep)
	return dep, nil
}

func (s *Service) StopDeployment(ctx context.Context, userID, deploymentID uuid.UUID) (Deployment, error) {
	dep, err := s.repo.FindDeploymentByIDForUser(ctx, deploymentID, userID)
	if err != nil {
		return Deployment{}, err
	}

	if dep.RuntimeID != nil && *dep.RuntimeID != "" && s.runtime != nil {
		if err := s.runtime.Stop(ctx, *dep.RuntimeID); err != nil {
			return Deployment{}, err
		}
	}

	now := s.nowFn()
	updated, err := s.repo.UpdateDeploymentStatus(ctx, dep.ID, StatusStopped, &now)
	if err != nil {
		return Deployment{}, err
	}
	updated.TemplateSlug = dep.TemplateSlug
	updated.TemplateName = dep.TemplateName
	s.enrichAccessURL(&updated)
	return updated, nil
}

func (s *Service) StartDeployment(ctx context.Context, userID, deploymentID uuid.UUID) (Deployment, error) {
	if s.runtime == nil {
		return Deployment{}, ErrRuntimeUnavailable
	}

	dep, err := s.repo.FindDeploymentByIDForUser(ctx, deploymentID, userID)
	if err != nil {
		return Deployment{}, err
	}
	s.syncRuntimeState(ctx, &dep)

	if dep.Status != StatusStopped {
		return Deployment{}, ErrDeploymentNotStopped
	}
	if dep.ExpiresAt != nil && dep.ExpiresAt.Before(s.nowFn()) {
		return Deployment{}, ErrDeploymentExpired
	}
	if dep.RuntimeID == nil || *dep.RuntimeID == "" {
		return Deployment{}, ErrRuntimeFailed
	}

	activeCount, err := s.repo.CountActiveDeploymentsByUser(ctx, userID)
	if err != nil {
		return Deployment{}, err
	}
	if activeCount >= MaxActiveDeploymentsPerUser {
		return Deployment{}, ErrQuotaExceeded
	}

	internalPort := 80
	if dep.InternalPort != nil && *dep.InternalPort > 0 {
		internalPort = *dep.InternalPort
	}

	info, err := s.runtime.Start(ctx, *dep.RuntimeID, internalPort)
	if err != nil {
		return Deployment{}, err
	}

	var pubPortPtr *int
	if info.PublicPort > 0 {
		p := info.PublicPort
		pubPortPtr = &p
	}

	updated, err := s.repo.UpdateDeploymentRuntime(ctx, dep.ID, info.RuntimeID, info.Status, pubPortPtr)
	if err != nil {
		return Deployment{}, err
	}
	updated.TemplateSlug = dep.TemplateSlug
	updated.TemplateName = dep.TemplateName
	s.enrichAccessURL(&updated)
	return updated, nil
}

func (s *Service) DeleteDeployment(ctx context.Context, userID, deploymentID uuid.UUID) error {
	dep, err := s.repo.FindDeploymentByIDForUser(ctx, deploymentID, userID)
	if err != nil {
		return err
	}
	s.syncRuntimeState(ctx, &dep)
	if dep.Status == StatusRunning || dep.Status == StatusCreating || dep.Status == StatusQueued {
		return ErrDeploymentActive
	}
	if dep.RuntimeID != nil && *dep.RuntimeID != "" && s.runtime != nil {
		if err := s.runtime.StopAndRemove(ctx, *dep.RuntimeID); err != nil {
			return err
		}
	}
	return s.repo.DeleteDeploymentByIDForUser(ctx, deploymentID, userID)
}

// syncRuntimeState queries real container state from Docker Engine for running deployments
// so status always reflects reality rather than stale DB rows.
func (s *Service) syncRuntimeState(ctx context.Context, dep *Deployment) {
	if s.runtime == nil || dep.RuntimeID == nil || *dep.RuntimeID == "" {
		return
	}
	if dep.Status != StatusRunning && dep.Status != StatusCreating {
		return
	}

	internalPort := 80
	if dep.InternalPort != nil && *dep.InternalPort > 0 {
		internalPort = *dep.InternalPort
	}

	info, err := s.runtime.Inspect(ctx, *dep.RuntimeID, internalPort)
	if err != nil {
		return
	}
	if info.Status != dep.Status {
		var stoppedAt *time.Time
		if info.Status == StatusStopped || info.Status == StatusFailed {
			now := s.nowFn()
			stoppedAt = &now
		}
		if updated, err := s.repo.UpdateDeploymentStatus(ctx, dep.ID, info.Status, stoppedAt); err == nil {
			dep.Status = updated.Status
			dep.StoppedAt = updated.StoppedAt
			dep.UpdatedAt = updated.UpdatedAt
		}
	}
}

// ResolveSubdomainTarget resolves a request host (e.g. "my-n8n-a1b2.cloudpod.my.id")
// to the internal container HTTP endpoint (e.g. "http://host.docker.internal:32768").
func (s *Service) ResolveSubdomainTarget(ctx context.Context, host string) (string, bool) {
	if s.baseDomain == "" {
		return "", false
	}
	cleanHost := stripHostPort(strings.ToLower(strings.TrimSpace(host)))
	suffix := "." + s.baseDomain
	if !strings.HasSuffix(cleanHost, suffix) {
		return "", false
	}
	sub := strings.TrimSuffix(cleanHost, suffix)
	if sub == "" || strings.Contains(sub, ".") {
		return "", false
	}

	dep, err := s.repo.FindDeploymentBySubdomain(ctx, sub)
	if err != nil {
		return "", false
	}
	if (dep.Status != StatusRunning && dep.Status != StatusCreating) || dep.PublicPort == nil || *dep.PublicPort <= 0 {
		return "", false
	}

	targetHost := "127.0.0.1"
	if s.probeHost != "" {
		targetHost = s.probeHost
	} else if s.publicHost != "" {
		targetHost = s.publicHost
	}
	return fmt.Sprintf("http://%s:%d", targetHost, *dep.PublicPort), true
}

func stripHostPort(host string) string {
	if idx := strings.LastIndex(host, ":"); idx != -1 && !strings.Contains(host[idx:], "]") {
		return host[:idx]
	}
	return host
}

func (s *Service) enrichAccessURL(dep *Deployment) {
	if dep.Status == StatusRunning && dep.PublicPort != nil && *dep.PublicPort > 0 {
		host := "127.0.0.1"
		if s.publicHost != "" {
			host = s.publicHost
		}
		probeHost := host
		if s.probeHost != "" {
			probeHost = s.probeHost
		}
		publicURL := fmt.Sprintf("http://%s:%d", host, *dep.PublicPort)
		if s.baseDomain != "" && dep.Subdomain != "" {
			publicURL = fmt.Sprintf("https://%s.%s", dep.Subdomain, s.baseDomain)
		}
		probeURL := fmt.Sprintf("http://%s:%d", probeHost, *dep.PublicPort)
		if s.probeFn != nil && !s.probeFn(probeURL) {
			dep.Status = StatusStarting
			dep.AccessURL = ""
			return
		}
		dep.AccessURL = publicURL
	} else {
		dep.AccessURL = ""
	}
}
