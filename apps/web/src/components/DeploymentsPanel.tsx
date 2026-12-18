import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import {
  ArrowLeft,
  Bot,
  Box,
  Cpu,
  ExternalLink,
  HardDrive,
  Loader2,
  Network,
  Play,
  Plus,
  RefreshCw,
  Search,
  Square,
  Terminal,
  Trash2,
} from 'lucide-react';
import {
  ApiError,
  createDeployment,
  deleteDeployment,
  fetchDeploymentCatalog,
  fetchDeployments,
  fetchWallet,
  startDeployment,
  stopDeployment,
  type Deployment,
  type DeploymentPlan,
  type DeploymentRegion,
  type DeploymentTemplate,
  type Wallet,
} from '../api/client';
import { cn } from '../lib/utils';
import { Alert } from './ui/alert';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card, CardContent, CardHeader, CardTitle } from './ui/card';
import { Input } from './ui/input';

type DeployStep = 'list' | 'catalog' | 'configure';

const idrFormatter = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  maximumFractionDigits: 0,
});

function formatIDR(amount: number): string {
  return idrFormatter.format(amount);
}

function formatRAM(mb: number): string {
  if (mb >= 1024) {
    const gb = mb / 1024;
    return `${Number.isInteger(gb) ? gb : gb.toFixed(1)} GB RAM`;
  }
  return `${mb} MB RAM`;
}

function formatExpiry(iso?: string): string {
  if (!iso) return '—';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return '—';
  return date.toLocaleDateString('en-US', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  });
}

function deployStatusVariant(status: string): 'success' | 'warning' | 'destructive' | 'secondary' {
  switch (status) {
    case 'running':
      return 'success';
    case 'starting':
    case 'creating':
    case 'queued':
      return 'warning';
    case 'failed':
      return 'destructive';
    default:
      return 'secondary';
  }
}

function RegionFlag({ countryCode }: { countryCode: string }) {
  if (countryCode === 'ID') {
    return (
      <svg
        viewBox="0 0 24 16"
        className="h-4 w-6 shrink-0 rounded-[2px] border border-border/60"
        aria-hidden="true"
      >
        <rect width="24" height="8" fill="#DC2626" />
        <rect y="8" width="24" height="8" fill="#FFFFFF" />
      </svg>
    );
  }
  if (countryCode === 'SG') {
    return (
      <svg
        viewBox="0 0 24 16"
        className="h-4 w-6 shrink-0 rounded-[2px] border border-border/60"
        aria-hidden="true"
      >
        <rect width="24" height="8" fill="#EF3340" />
        <rect y="8" width="24" height="8" fill="#FFFFFF" />
        <circle cx="6.2" cy="4" r="2.4" fill="#FFFFFF" />
        <circle cx="7.1" cy="4" r="2.1" fill="#EF3340" />
        <circle cx="8.6" cy="2.9" r="0.45" fill="#FFFFFF" />
        <circle cx="9.8" cy="3.6" r="0.45" fill="#FFFFFF" />
        <circle cx="9.4" cy="4.9" r="0.45" fill="#FFFFFF" />
        <circle cx="7.9" cy="4.9" r="0.45" fill="#FFFFFF" />
        <circle cx="7.5" cy="3.6" r="0.45" fill="#FFFFFF" />
      </svg>
    );
  }
  return (
    <span className="text-xs font-bold tracking-wide text-muted-foreground">{countryCode}</span>
  );
}

function TemplateIcon({
  slug,
  comingSoon,
  size = 'md',
}: {
  slug: string;
  comingSoon?: boolean;
  size?: 'sm' | 'md';
}) {
  const boxSize = size === 'sm' ? 'h-9 w-9' : 'h-10 w-10';
  const iconSize = size === 'sm' ? 'h-4 w-4' : 'h-5 w-5';

  if (slug === 'n8n') {
    return (
      <div
        className={cn(
          'flex shrink-0 items-center justify-center rounded-lg bg-[#EA4B71]/12 text-[#EA4B71]',
          boxSize,
        )}
      >
        {/* n8n workflow nodes mark */}
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          className={size === 'sm' ? 'h-5 w-5' : 'h-6 w-6'}
          aria-hidden="true"
        >
          <circle cx="5" cy="12" r="2.2" />
          <circle cx="12" cy="12" r="2.2" />
          <circle cx="19" cy="7" r="2.2" />
          <circle cx="19" cy="17" r="2.2" />
          <path d="M7.2 12h2.6" />
          <path d="M14.2 12c1.4 0 1.6-5 2.6-5" />
          <path d="M14.2 12c1.4 0 1.6 5 2.6 5" />
        </svg>
      </div>
    );
  }

  const baseTone = comingSoon
    ? 'bg-muted text-muted-foreground'
    : 'bg-accent text-primary';

  let IconComp = Box;
  if (slug === 'hermes') IconComp = Bot;
  else if (slug === 'openclaw') IconComp = Terminal;
  else if (slug === 'openrouter') IconComp = Network;

  return (
    <div className={cn('flex shrink-0 items-center justify-center rounded-lg', boxSize, baseTone)}>
      <IconComp className={iconSize} />
    </div>
  );
}

export function DeploymentsPanel() {
  const [step, setStep] = useState<DeployStep>('list');
  const [templates, setTemplates] = useState<DeploymentTemplate[]>([]);
  const [plans, setPlans] = useState<DeploymentPlan[]>([]);
  const [regions, setRegions] = useState<DeploymentRegion[]>([]);
  const [deployments, setDeployments] = useState<Deployment[]>([]);
  const [wallet, setWallet] = useState<Wallet | null>(null);

  const [searchQuery, setSearchQuery] = useState('');
  const [selectedTemplate, setSelectedTemplate] = useState<DeploymentTemplate | null>(null);
  const [selectedPlanSlug, setSelectedPlanSlug] = useState<string>('starter');
  const [selectedRegionCode, setSelectedRegionCode] = useState<string>('id-jakarta');
  const [billingCycle, setBillingCycle] = useState<'monthly' | 'yearly'>('monthly');
  const [name, setName] = useState('');

  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [deploying, setDeploying] = useState(false);
  const [deployError, setDeployError] = useState<string | null>(null);
  const [startingId, setStartingId] = useState<string | null>(null);
  const [stoppingId, setStoppingId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const loadAll = useCallback(async (isInitial = false) => {
    if (isInitial) {
      setLoading(true);
    } else {
      setRefreshing(true);
    }
    setError(null);
    try {
      const [catalog, deps, userWallet] = await Promise.all([
        fetchDeploymentCatalog(),
        fetchDeployments(),
        fetchWallet(),
      ]);
      setTemplates(catalog.templates ?? []);
      setPlans(catalog.plans ?? []);
      setRegions(catalog.regions ?? []);
      setDeployments(deps ?? []);
      setWallet(userWallet);

      if (catalog.plans?.length) {
        setSelectedPlanSlug((prev) =>
          catalog.plans.some((p) => p.slug === prev) ? prev : catalog.plans[0].slug,
        );
      }
      if (catalog.regions?.length) {
        const defaultReg = catalog.regions.find((r) => r.available) ?? catalog.regions[0];
        setSelectedRegionCode((prev) =>
          catalog.regions.some((r) => r.code === prev && r.available) ? prev : defaultReg.code,
        );
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load deployments.');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void loadAll(true);
  }, [loadAll]);

  // Auto-poll every 3 seconds while any deployment is still booting (starting/creating).
  const hasBootingDeployment = deployments.some(
    (d) => d.status === 'starting' || d.status === 'creating' || d.status === 'queued',
  );

  useEffect(() => {
    if (step !== 'list' || !hasBootingDeployment) return;
    const timer = window.setInterval(() => {
      fetchDeployments()
        .then((deps) => setDeployments(deps ?? []))
        .catch(() => {
          // ignore transient poll errors
        });
    }, 3000);
    return () => window.clearInterval(timer);
  }, [step, hasBootingDeployment]);

  const filteredTemplates = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return templates;
    return templates.filter(
      (t) =>
        t.name.toLowerCase().includes(q) ||
        t.description.toLowerCase().includes(q) ||
        t.slug.toLowerCase().includes(q),
    );
  }, [templates, searchQuery]);

  const selectedPlan = useMemo(
    () => plans.find((p) => p.slug === selectedPlanSlug) ?? plans[0] ?? null,
    [plans, selectedPlanSlug],
  );

  const selectedRegion = useMemo(
    () => regions.find((r) => r.code === selectedRegionCode) ?? regions[0] ?? null,
    [regions, selectedRegionCode],
  );

  const currentPriceIDR = useMemo(() => {
    if (!selectedPlan) return 0;
    return billingCycle === 'yearly'
      ? selectedPlan.yearly_price_idr || selectedPlan.price_idr * 10
      : selectedPlan.price_idr;
  }, [selectedPlan, billingCycle]);

  const insufficientBalance = wallet !== null && selectedPlan !== null && wallet.balance_idr < currentPriceIDR;

  function openCatalog() {
    setSearchQuery('');
    setDeployError(null);
    setStep('catalog');
  }

  function selectTemplate(tmpl: DeploymentTemplate) {
    if (tmpl.coming_soon) return;
    setSelectedTemplate(tmpl);
    setName('');
    setBillingCycle('monthly');
    setDeployError(null);
    if (plans.length > 0) {
      setSelectedPlanSlug(plans[0].slug);
    }
    setStep('configure');
  }

  async function handleDeploy(e: FormEvent) {
    e.preventDefault();
    setDeployError(null);

    if (!selectedTemplate || !selectedPlan || !selectedRegion) {
      setDeployError('Please select a valid template, region, and plan.');
      return;
    }
    if (name.trim().length < 2) {
      setDeployError('App name must be at least 2 characters.');
      return;
    }
    if (insufficientBalance) {
      setDeployError('Insufficient wallet balance. Please top up in Billing first.');
      return;
    }

    setDeploying(true);
    try {
      await createDeployment({
        template_slug: selectedTemplate.slug,
        name: name.trim(),
        plan_slug: selectedPlan.slug,
        region: selectedRegion.code,
        billing_cycle: billingCycle,
      });
      setName('');
      setSelectedTemplate(null);
      setStep('list');
      await loadAll(false);
    } catch (err) {
      if (err instanceof ApiError) {
        setDeployError(err.message);
      } else if (err instanceof Error) {
        setDeployError(err.message);
      } else {
        setDeployError('Failed to deploy container.');
      }
    } finally {
      setDeploying(false);
    }
  }

  async function handleStart(id: string) {
    setStartingId(id);
    setError(null);
    try {
      await startDeployment(id);
      await loadAll(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to start container.');
    } finally {
      setStartingId(null);
    }
  }

  async function handleStop(id: string) {
    setStoppingId(id);
    setError(null);
    try {
      await stopDeployment(id);
      await loadAll(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to stop container.');
    } finally {
      setStoppingId(null);
    }
  }

  async function handleDelete(dep: Deployment) {
    if (!window.confirm(`Delete deployment "${dep.name}" from your history?`)) {
      return;
    }
    setDeletingId(dep.id);
    setError(null);
    try {
      await deleteDeployment(dep.id);
      await loadAll(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete deployment.');
    } finally {
      setDeletingId(null);
    }
  }

  if (loading) {
    return (
      <Card>
        <CardContent className="py-10 text-center text-sm text-muted-foreground">
          Loading application catalog and deployments...
        </CardContent>
      </Card>
    );
  }

  // Step 2: Template Catalog
  if (step === 'catalog') {
    return (
      <div className="space-y-6">
        <div className="flex items-start gap-3">
          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={() => setStep('list')}
            aria-label="Back to Deployments"
            className="mt-0.5 shrink-0"
          >
            <ArrowLeft className="h-4 w-4" />
          </Button>
          <div>
            <h2 className="text-xl font-semibold tracking-tight text-foreground">New Deployment</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              Choose an app template to add to your account.
            </p>
          </div>
        </div>

        <div className="relative w-full sm:w-72">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Search app templates..."
            className="bg-card pl-9"
          />
        </div>

        {filteredTemplates.length === 0 ? (
          <Card>
            <CardContent className="py-12 text-center text-sm text-muted-foreground">
              No templates match "{searchQuery}".
            </CardContent>
          </Card>
        ) : (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
            {filteredTemplates.map((tmpl) => (
              <Card
                key={tmpl.id}
                className={cn(
                  'flex flex-col justify-between transition-opacity',
                  tmpl.coming_soon && 'opacity-75',
                )}
              >
                <CardContent className="flex flex-1 flex-col p-5">
                  <div className="flex items-start justify-between gap-2">
                    <TemplateIcon slug={tmpl.slug} comingSoon={tmpl.coming_soon} />
                    {tmpl.coming_soon && <Badge variant="secondary">Coming Soon</Badge>}
                  </div>

                  <h3 className="mt-4 text-base font-semibold text-foreground">{tmpl.name}</h3>
                  <p className="mt-1.5 flex-1 text-xs leading-relaxed text-muted-foreground">
                    {tmpl.description}
                  </p>

                  <p className="mt-4 text-xs font-medium text-muted-foreground">
                    Starts from {formatIDR(tmpl.starting_price_idr)}/month
                  </p>

                  <Button
                    type="button"
                    variant={tmpl.coming_soon ? 'secondary' : 'default'}
                    disabled={tmpl.coming_soon}
                    className="mt-3 w-full"
                    onClick={() => selectTemplate(tmpl)}
                  >
                    {tmpl.coming_soon ? 'Coming Soon' : 'Deploy'}
                  </Button>
                </CardContent>
              </Card>
            ))}
          </div>
        )}
      </div>
    );
  }

  // Step 3: Configuration & Deployment Summary
  if (step === 'configure' && selectedTemplate && selectedPlan && selectedRegion) {
    return (
      <div className="space-y-6">
        <div className="flex items-start gap-3">
          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={() => setStep('catalog')}
            aria-label="Back to Templates"
            className="mt-0.5 shrink-0"
          >
            <ArrowLeft className="h-4 w-4" />
          </Button>
          <div>
            <h2 className="text-xl font-semibold tracking-tight text-foreground">
              Deploy {selectedTemplate.name}
            </h2>
            <p className="mt-1 text-sm text-muted-foreground">
              Configure and deploy your app in seconds.
            </p>
          </div>
        </div>

        <form onSubmit={handleDeploy} className="grid grid-cols-1 items-start gap-6 lg:grid-cols-3">
          <div className="space-y-6 lg:col-span-2">
            {/* App Configuration */}
            <Card>
              <CardHeader className="border-b border-border py-4">
                <CardTitle>App Configuration</CardTitle>
              </CardHeader>
              <CardContent className="pt-5">
                <div className="space-y-2">
                  <label
                    htmlFor="deployment-name"
                    className="block text-sm font-medium text-foreground"
                  >
                    App Name
                  </label>
                  <Input
                    id="deployment-name"
                    type="text"
                    required
                    minLength={2}
                    maxLength={60}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="Enter your app name (e.g. my-n8n-workflow)"
                    className="bg-card"
                    autoFocus
                  />
                </div>
              </CardContent>
            </Card>

            {/* Choose Region */}
            <Card>
              <CardHeader className="border-b border-border py-4">
                <CardTitle>Choose Region</CardTitle>
              </CardHeader>
              <CardContent className="pt-5">
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  {regions.map((region) => {
                    const isSelected = selectedRegion.code === region.code;
                    return (
                      <button
                        key={region.code}
                        type="button"
                        disabled={!region.available}
                        onClick={() => region.available && setSelectedRegionCode(region.code)}
                        className={cn(
                          'flex items-center justify-between rounded-lg border p-3.5 text-left transition-colors',
                          !region.available
                            ? 'cursor-not-allowed border-border bg-muted/40 opacity-60'
                            : isSelected
                              ? 'cursor-pointer border-primary bg-accent/50'
                              : 'cursor-pointer border-border bg-card hover:bg-accent/40',
                        )}
                      >
                        <div className="flex items-center gap-2.5">
                          <RegionFlag countryCode={region.country_code} />
                          <span className="text-sm font-medium text-foreground">{region.name}</span>
                        </div>
                        {!region.available ? (
                          <Badge variant="secondary" className="text-[11px]">
                            Coming Soon
                          </Badge>
                        ) : (
                          <span
                            className={cn(
                              'flex h-4 w-4 items-center justify-center rounded-full border',
                              isSelected ? 'border-primary bg-primary' : 'border-muted-foreground/40',
                            )}
                          >
                            {isSelected && <span className="h-1.5 w-1.5 rounded-full bg-white" />}
                          </span>
                        )}
                      </button>
                    );
                  })}
                </div>
              </CardContent>
            </Card>

            {/* Choose Plan */}
            <Card>
              <CardHeader className="border-b border-border py-4">
                <CardTitle>Choose Plan</CardTitle>
              </CardHeader>
              <CardContent className="space-y-3 pt-5">
                {plans.map((plan) => {
                  const isSelected = selectedPlan.slug === plan.slug;
                  return (
                    <button
                      key={plan.slug}
                      type="button"
                      onClick={() => setSelectedPlanSlug(plan.slug)}
                      className={cn(
                        'flex w-full items-start justify-between gap-4 rounded-lg border p-4 text-left transition-colors cursor-pointer',
                        isSelected
                          ? 'border-primary bg-accent/50'
                          : 'border-border bg-card hover:bg-accent/40',
                      )}
                    >
                      <div className="flex items-start gap-3">
                        <div className="mt-0.5">
                          <TemplateIcon slug={selectedTemplate.slug} size="sm" />
                        </div>
                        <div>
                          <div className="text-sm font-semibold text-foreground">
                            {selectedTemplate.name} ({plan.name})
                          </div>
                          <p className="mt-0.5 text-xs text-muted-foreground">{plan.description}</p>
                          <div className="mt-2 flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
                            <span className="inline-flex items-center gap-1">
                              <Cpu className="h-3.5 w-3.5" />
                              {plan.cpu_limit} vCPU
                            </span>
                            <span className="inline-flex items-center gap-1">
                              <HardDrive className="h-3.5 w-3.5" />
                              {formatRAM(plan.memory_limit_mb)}
                            </span>
                          </div>
                          <div className="mt-2.5 text-sm font-semibold text-foreground">
                            {formatIDR(plan.price_idr)}
                            <span className="text-xs font-normal text-muted-foreground">/month</span>
                          </div>
                        </div>
                      </div>

                      <span
                        className={cn(
                          'mt-1 flex h-4 w-4 shrink-0 items-center justify-center rounded-full border',
                          isSelected ? 'border-primary bg-primary' : 'border-muted-foreground/40',
                        )}
                      >
                        {isSelected && <span className="h-1.5 w-1.5 rounded-full bg-white" />}
                      </span>
                    </button>
                  );
                })}
              </CardContent>
            </Card>

            {/* Billing Cycle */}
            <Card>
              <CardHeader className="border-b border-border py-4">
                <CardTitle>Billing Cycle</CardTitle>
              </CardHeader>
              <CardContent className="space-y-3 pt-5">
                <button
                  type="button"
                  onClick={() => setBillingCycle('monthly')}
                  className={cn(
                    'flex w-full items-center justify-between rounded-lg border p-4 text-left transition-colors cursor-pointer',
                    billingCycle === 'monthly'
                      ? 'border-primary bg-accent/50'
                      : 'border-border bg-card hover:bg-accent/40',
                  )}
                >
                  <div>
                    <div className="text-sm font-semibold text-foreground">Monthly</div>
                    <div className="mt-0.5 text-xs text-muted-foreground">
                      Billed monthly (active for 30 days)
                    </div>
                  </div>
                  <div className="flex items-center gap-3">
                    <span className="text-sm font-semibold text-foreground">
                      {formatIDR(selectedPlan.price_idr)}/month
                    </span>
                    <span
                      className={cn(
                        'flex h-4 w-4 shrink-0 items-center justify-center rounded-full border',
                        billingCycle === 'monthly'
                          ? 'border-primary bg-primary'
                          : 'border-muted-foreground/40',
                      )}
                    >
                      {billingCycle === 'monthly' && (
                        <span className="h-1.5 w-1.5 rounded-full bg-white" />
                      )}
                    </span>
                  </div>
                </button>

                <button
                  type="button"
                  onClick={() => setBillingCycle('yearly')}
                  className={cn(
                    'flex w-full items-center justify-between rounded-lg border p-4 text-left transition-colors cursor-pointer',
                    billingCycle === 'yearly'
                      ? 'border-primary bg-accent/50'
                      : 'border-border bg-card hover:bg-accent/40',
                  )}
                >
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-semibold text-foreground">Yearly</span>
                      <Badge variant="success" className="text-[11px]">
                        Save 17%
                      </Badge>
                    </div>
                    <div className="mt-0.5 text-xs text-muted-foreground">
                      Billed annually (active for 365 days)
                    </div>
                  </div>
                  <div className="flex items-center gap-3">
                    <span className="text-sm font-semibold text-foreground">
                      {formatIDR(selectedPlan.yearly_price_idr || selectedPlan.price_idr * 10)}/year
                    </span>
                    <span
                      className={cn(
                        'flex h-4 w-4 shrink-0 items-center justify-center rounded-full border',
                        billingCycle === 'yearly'
                          ? 'border-primary bg-primary'
                          : 'border-muted-foreground/40',
                      )}
                    >
                      {billingCycle === 'yearly' && (
                        <span className="h-1.5 w-1.5 rounded-full bg-white" />
                      )}
                    </span>
                  </div>
                </button>
              </CardContent>
            </Card>
          </div>

          {/* Deployment Summary */}
          <Card className="lg:sticky lg:top-20">
            <CardHeader className="border-b border-border py-4">
              <CardTitle>Deployment Summary</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4 pt-5">
              <dl className="space-y-3 text-sm">
                <div>
                  <dt className="text-xs text-muted-foreground">App Type</dt>
                  <dd className="mt-0.5 font-medium text-foreground">{selectedTemplate.name}</dd>
                </div>
                <div>
                  <dt className="text-xs text-muted-foreground">Region</dt>
                  <dd className="mt-0.5 font-medium text-foreground">
                    {selectedRegion.name} ({selectedRegion.country_code})
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted-foreground">Plan</dt>
                  <dd className="mt-0.5 font-medium text-foreground">
                    {selectedPlan.name} ({selectedPlan.cpu_limit} vCPU ·{' '}
                    {formatRAM(selectedPlan.memory_limit_mb)})
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted-foreground">Billing Cycle</dt>
                  <dd className="mt-0.5 font-medium text-foreground">
                    {billingCycle === 'yearly' ? 'Yearly' : 'Monthly'}
                  </dd>
                </div>
              </dl>

              <div className="space-y-2 border-t border-border pt-4">
                <div className="flex items-center justify-between">
                  <span className="text-sm font-medium text-foreground">Cost</span>
                  <span className="text-base font-semibold text-primary">
                    {formatIDR(currentPriceIDR)}/{billingCycle === 'yearly' ? 'year' : 'month'}
                  </span>
                </div>
                {wallet && (
                  <div className="flex items-center justify-between text-xs text-muted-foreground">
                    <span>Available Balance</span>
                    <span
                      className={cn(
                        'font-medium',
                        insufficientBalance ? 'text-destructive' : 'text-foreground',
                      )}
                    >
                      {formatIDR(wallet.balance_idr)}
                    </span>
                  </div>
                )}
              </div>

              {insufficientBalance && (
                <Alert variant="destructive">
                  Insufficient balance. Please top up your wallet in Billing before deploying.
                </Alert>
              )}

              {deployError && <Alert variant="destructive">{deployError}</Alert>}

              <Button
                type="submit"
                className="w-full"
                disabled={deploying || insufficientBalance}
              >
                {deploying ? 'Deploying App...' : 'Deploy App'}
              </Button>
            </CardContent>
          </Card>
        </form>
      </div>
    );
  }

  // Step 1: Deployments List (Default)
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Deployments</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            Launch and manage your containerized applications.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => void loadAll(false)}
            disabled={refreshing}
          >
            <RefreshCw className={cn('h-3.5 w-3.5', refreshing && 'animate-spin')} />
            {refreshing ? 'Refreshing...' : 'Refresh'}
          </Button>
          <Button size="sm" onClick={openCatalog}>
            <Plus className="h-4 w-4" />
            New Deployment
          </Button>
        </div>
      </div>

      {error && <Alert variant="destructive">{error}</Alert>}

      <Card className="overflow-hidden">
        {deployments.length === 0 ? (
          <div className="px-6 py-12 text-center">
            <p className="text-xs text-muted-foreground">No deployments found yet.</p>
            <Button size="sm" className="mt-4" onClick={openCatalog}>
              <Plus className="h-4 w-4" />
              New Deployment
            </Button>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-border bg-muted/60 text-muted-foreground">
                <tr>
                  <th className="py-3 pl-6 pr-4 font-medium">Name</th>
                  <th className="py-3 pr-4 font-medium">Type</th>
                  <th className="py-3 pr-4 font-medium">Status</th>
                  <th className="py-3 pr-4 font-medium">Plan</th>
                  <th className="py-3 pr-4 font-medium">Expiry</th>
                  <th className="py-3 pl-4 pr-6 text-right font-medium">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {deployments.map((dep) => {
                  const isBusy =
                    startingId === dep.id || stoppingId === dep.id || deletingId === dep.id;
                  return (
                    <tr key={dep.id} className="transition-colors hover:bg-muted/30">
                      <td className="py-3.5 pl-6 pr-4">
                        <div className="font-medium text-foreground">{dep.name}</div>
                        {dep.runtime_id && (
                          <div className="mt-0.5 font-mono text-[11px] text-muted-foreground">
                            {dep.runtime_id.slice(0, 12)}
                          </div>
                        )}
                      </td>
                      <td className="py-3.5 pr-4 text-muted-foreground">
                        {dep.template_name ?? dep.template_slug}
                      </td>
                      <td className="py-3.5 pr-4">
                        <Badge variant={deployStatusVariant(dep.status)}>{dep.status}</Badge>
                      </td>
                      <td className="py-3.5 pr-4">
                        <div className="font-medium text-foreground">
                          {dep.plan_name ?? 'Starter'}
                        </div>
                        {dep.cpu_limit && dep.memory_limit_mb && (
                          <div className="mt-0.5 text-[11px] text-muted-foreground">
                            {dep.cpu_limit} vCPU · {formatRAM(dep.memory_limit_mb)}
                          </div>
                        )}
                      </td>
                      <td className="py-3.5 pr-4 text-muted-foreground">
                        {formatExpiry(dep.expires_at)}
                      </td>
                      <td className="py-3.5 pl-4 pr-6">
                        <div className="flex items-center justify-end gap-2">
                          {dep.status === 'starting' || dep.status === 'creating' ? (
                            <>
                              <span className="inline-flex items-center gap-1.5 px-2 text-xs text-muted-foreground">
                                <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                Starting app...
                              </span>
                              <Button
                                variant="destructive"
                                size="sm"
                                className="h-7 px-2.5 text-xs"
                                onClick={() => void handleStop(dep.id)}
                                disabled={isBusy}
                              >
                                <Square className="h-3 w-3 fill-current" />
                                {stoppingId === dep.id ? 'Stopping...' : 'Stop'}
                              </Button>
                            </>
                          ) : dep.status === 'running' ? (
                            <>
                              {dep.access_url && (
                                <a
                                  href={dep.access_url}
                                  target="_blank"
                                  rel="noopener noreferrer"
                                  className="inline-flex h-7 items-center gap-1 rounded-md border border-border bg-card px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-accent"
                                >
                                  Open App
                                  <ExternalLink className="h-3 w-3" />
                                </a>
                              )}
                              <Button
                                variant="destructive"
                                size="sm"
                                className="h-7 px-2.5 text-xs"
                                onClick={() => void handleStop(dep.id)}
                                disabled={isBusy}
                              >
                                <Square className="h-3 w-3 fill-current" />
                                {stoppingId === dep.id ? 'Stopping...' : 'Stop'}
                              </Button>
                            </>
                          ) : (
                            <>
                              {dep.status === 'stopped' && (
                                <Button
                                  variant="outline"
                                  size="sm"
                                  className="h-7 px-2.5 text-xs"
                                  onClick={() => void handleStart(dep.id)}
                                  disabled={isBusy}
                                >
                                  <Play className="h-3 w-3 fill-current" />
                                  {startingId === dep.id ? 'Starting...' : 'Start'}
                                </Button>
                              )}
                              <Button
                                variant="outline"
                                size="sm"
                                className="h-7 px-2.5 text-xs text-destructive hover:bg-destructive/10 hover:text-destructive"
                                onClick={() => void handleDelete(dep)}
                                disabled={isBusy}
                              >
                                <Trash2 className="h-3 w-3" />
                                {deletingId === dep.id ? 'Deleting...' : 'Delete'}
                              </Button>
                            </>
                          )}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
