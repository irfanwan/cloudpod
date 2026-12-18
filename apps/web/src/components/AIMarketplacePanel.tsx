import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import {
  Check,
  Copy,
  KeyRound,
  Loader2,
  Play,
  Plus,
  RefreshCw,
  Trash2,
  X,
} from 'lucide-react';
import {
  API_BASE_URL,
  ApiError,
  createAIAPIKey,
  deleteAIAPIKey,
  fetchAIAPIKeys,
  fetchAIProducts,
  fetchAIUsages,
  testExternalAIAPI,
  type AIAPIKey,
  type AIProduct,
  type AIUsage,
  type ExecuteAIUsageResult,
} from '../api/client';
import { cn } from '../lib/utils';
import { Alert } from './ui/alert';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card, CardContent } from './ui/card';
import { Input } from './ui/input';
import { Select, type SelectOption } from './ui/select';
import { Textarea } from './ui/textarea';

interface AIMarketplacePanelProps {
  onUsageCompleted?: () => void;
}

type AITab = 'models' | 'keys' | 'usage';

const idrFormatter = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  maximumFractionDigits: 0,
});

function formatIDR(amount: number): string {
  return idrFormatter.format(amount);
}

function formatDate(iso?: string): string {
  if (!iso) return 'Never';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  return d.toLocaleString('en-US', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function usageStatusVariant(status: string): 'success' | 'destructive' | 'warning' {
  if (status === 'succeeded') return 'success';
  if (status === 'failed') return 'destructive';
  return 'warning';
}

const COMING_SOON_MODELS = [
  {
    slug: 'gpt-4o',
    name: 'GPT-4o',
    provider: 'openai' as const,
    model: 'gpt-4o',
    description: 'Flagship multimodal reasoning model by OpenAI.',
  },
  {
    slug: 'claude-sonnet',
    name: 'Claude Sonnet',
    provider: 'anthropic' as const,
    model: 'claude-sonnet',
    description: 'High-intelligence coding and writing model by Anthropic.',
  },
];

function ProviderLogo({
  provider,
  className = 'h-5 w-5',
}: {
  provider: 'gemini' | 'openai' | 'anthropic';
  className?: string;
}) {
  if (provider === 'openai') {
    return (
      <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
        <svg viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
          <path
            d="M12 2.75a4.5 4.5 0 0 1 4.27 3.1 4.5 4.5 0 0 1 3.48 4.38 4.5 4.5 0 0 1-1.95 3.72 4.5 4.5 0 0 1-2.55 6.8 4.5 4.5 0 0 1-4.8-1.37 4.5 4.5 0 0 1-6.2-1.95 4.5 4.5 0 0 1-.4-4.38 4.5 4.5 0 0 1 1.95-6.93 4.5 4.5 0 0 1 4.2-3.37Z"
            stroke="currentColor"
            strokeWidth="1.75"
            strokeLinejoin="round"
          />
          <circle cx="12" cy="12" r="2.25" stroke="currentColor" strokeWidth="1.75" />
        </svg>
      </div>
    );
  }

  if (provider === 'anthropic') {
    return (
      <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-muted text-[#D97757]">
        <svg viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
          <path
            d="M12 3v18M3 12h18M5.64 5.64l12.72 12.72M18.36 5.64 5.64 18.36"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
          />
        </svg>
      </div>
    );
  }

  return (
    <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-[#4285F4]/12 text-[#4285F4]">
      <svg viewBox="0 0 24 24" fill="currentColor" className={className} aria-hidden="true">
        <path d="M12 2C12.8 7.2 16.8 11.2 22 12C16.8 12.8 12.8 16.8 12 22C11.2 16.8 7.2 12.8 2 12C7.2 11.2 11.2 7.2 12 2Z" />
      </svg>
    </div>
  );
}

export function AIMarketplacePanel({ onUsageCompleted }: AIMarketplacePanelProps) {
  const [activeTab, setActiveTab] = useState<AITab>('models');
  const [products, setProducts] = useState<AIProduct[]>([]);
  const [apiKeys, setApiKeys] = useState<AIAPIKey[]>([]);
  const [usages, setUsages] = useState<AIUsage[]>([]);

  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Create API key modal state
  const [createModalOpen, setCreateModalOpen] = useState(false);
  const [newKeyName, setNewKeyName] = useState('');
  const [creatingKey, setCreatingKey] = useState(false);
  const [createKeyError, setCreateKeyError] = useState<string | null>(null);
  const [newlyCreatedKey, setNewlyCreatedKey] = useState<string | null>(null);
  const [copiedKey, setCopiedKey] = useState(false);
  const [deletingKeyId, setDeletingKeyId] = useState<string | null>(null);

  // Test API modal state
  const [testModalOpen, setTestModalOpen] = useState(false);
  const [testApiKey, setTestApiKey] = useState('');
  const [testModelSlug, setTestModelSlug] = useState('');
  const [testPrompt, setTestPrompt] = useState(
    'Say hello from CloudPod AI API in one short sentence.',
  );
  const [testingAPI, setTestingAPI] = useState(false);
  const [testError, setTestError] = useState<string | null>(null);
  const [testResult, setTestResult] = useState<ExecuteAIUsageResult | null>(null);
  const [copiedCurl, setCopiedCurl] = useState(false);

  const loadAll = useCallback(async (isInitial = false) => {
    if (isInitial) setLoading(true);
    else setRefreshing(true);
    setError(null);
    try {
      const [prodRes, keysList, usageList] = await Promise.all([
        fetchAIProducts(),
        fetchAIAPIKeys(),
        fetchAIUsages(),
      ]);
      setProducts(prodRes.products ?? []);
      setApiKeys(keysList ?? []);
      setUsages(usageList ?? []);
      if (prodRes.products?.length) {
        setTestModelSlug((prev) =>
          prodRes.products.some((p) => p.slug === prev) ? prev : prodRes.products[0].slug,
        );
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load AI data.');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void loadAll(true);
  }, [loadAll]);

  const modelOptions: SelectOption[] = useMemo(
    () =>
      products.map((p) => ({
        value: p.slug,
        label:
          p.price_per_unit_idr === 0
            ? `${p.name} (Free)`
            : `${p.name} (${formatIDR(p.price_per_unit_idr)}/req)`,
      })),
    [products],
  );

  async function handleCreateKey(e: FormEvent) {
    e.preventDefault();
    setCreateKeyError(null);
    if (newKeyName.trim().length < 2) {
      setCreateKeyError('Key name must be at least 2 characters.');
      return;
    }

    setCreatingKey(true);
    try {
      const res = await createAIAPIKey(newKeyName.trim());
      setNewlyCreatedKey(res.secret_key);
      setTestApiKey(res.secret_key);
      setNewKeyName('');
      setCreateModalOpen(false);
      setActiveTab('keys');
      await loadAll(false);
    } catch (err) {
      setCreateKeyError(err instanceof Error ? err.message : 'Failed to create API key.');
    } finally {
      setCreatingKey(false);
    }
  }

  async function handleDeleteKey(k: AIAPIKey) {
    if (!window.confirm(`Revoke and delete API key "${k.name}"?`)) {
      return;
    }
    setDeletingKeyId(k.id);
    setError(null);
    try {
      await deleteAIAPIKey(k.id);
      await loadAll(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to revoke API key.');
    } finally {
      setDeletingKeyId(null);
    }
  }

  async function handleCopyText(text: string, which: 'key' | 'curl') {
    try {
      await navigator.clipboard.writeText(text);
      if (which === 'key') {
        setCopiedKey(true);
        setTimeout(() => setCopiedKey(false), 2000);
      } else {
        setCopiedCurl(true);
        setTimeout(() => setCopiedCurl(false), 2000);
      }
    } catch {
      // ignore clipboard errors
    }
  }

  function openTestModal(prefillKey?: string) {
    if (prefillKey) {
      setTestApiKey(prefillKey);
    }
    setTestError(null);
    setTestResult(null);
    setTestModalOpen(true);
  }

  async function handleRunAPITest(e: FormEvent) {
    e.preventDefault();
    setTestError(null);
    setTestResult(null);

    if (!testApiKey.trim()) {
      setTestError('Please paste an API key (cp_live_...). Create one first if needed.');
      return;
    }
    if (!testModelSlug) {
      setTestError('Please select a model.');
      return;
    }
    if (!testPrompt.trim()) {
      setTestError('Please enter a prompt.');
      return;
    }

    setTestingAPI(true);
    try {
      const res = await testExternalAIAPI({
        api_key: testApiKey.trim(),
        product_slug: testModelSlug,
        prompt: testPrompt.trim(),
      });
      setTestResult(res);
      await loadAll(false);
      onUsageCompleted?.();
    } catch (err) {
      if (err instanceof ApiError) {
        setTestError(err.message);
      } else if (err instanceof Error) {
        setTestError(err.message);
      } else {
        setTestError('API test failed.');
      }
    } finally {
      setTestingAPI(false);
    }
  }

  const curlSnippet = `curl -X POST "${API_BASE_URL}/api/v1/ai/external/chat" \\
  -H "Content-Type: application/json" \\
  -H "Authorization: Bearer ${testApiKey.trim() || 'cp_live_YOUR_API_KEY'}" \\
  -d '{"product_slug":"${testModelSlug || 'gemini-flash-lite-free'}","prompt":"${testPrompt.replace(/"/g, '\\"')}"}'`;

  if (loading) {
    return (
      <Card>
        <CardContent className="py-10 text-center text-sm text-muted-foreground">
          Loading AI models, API keys, and usage history...
        </CardContent>
      </Card>
    );
  }

  return (
    <div className="space-y-6">
      {/* Page Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">AI</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            Manage AI models, API keys, and usage history.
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
          <Button
            size="sm"
            onClick={() => {
              setCreateKeyError(null);
              setNewKeyName('');
              setCreateModalOpen(true);
            }}
          >
            <Plus className="h-4 w-4" />
            Create API Key
          </Button>
        </div>
      </div>

      {error && <Alert variant="destructive">{error}</Alert>}

      {/* One-time newly created secret key banner */}
      {newlyCreatedKey && (
        <Card className="border-primary/40 bg-accent/40">
          <CardContent className="space-y-3 p-4">
            <div className="flex items-start justify-between gap-3">
              <div>
                <p className="text-sm font-semibold text-foreground">API Key Created</p>
                <p className="mt-0.5 text-xs text-muted-foreground">
                  Copy and store this secret key now. For your security, it will not be shown again.
                </p>
              </div>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-7 w-7"
                onClick={() => setNewlyCreatedKey(null)}
                aria-label="Dismiss"
              >
                <X className="h-4 w-4" />
              </Button>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <code className="flex-1 truncate rounded-lg border border-border bg-card px-3 py-2 font-mono text-xs text-foreground">
                {newlyCreatedKey}
              </code>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => void handleCopyText(newlyCreatedKey, 'key')}
              >
                {copiedKey ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                {copiedKey ? 'Copied' : 'Copy'}
              </Button>
              <Button
                type="button"
                size="sm"
                onClick={() => openTestModal(newlyCreatedKey)}
              >
                <Play className="h-3.5 w-3.5" />
                Test Key
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      {/* Tabs */}
      <div className="flex items-center gap-6 border-b border-border">
        {(
          [
            { id: 'models', label: 'Models' },
            { id: 'keys', label: `API Keys (${apiKeys.length})` },
            { id: 'usage', label: `Usage History (${usages.length})` },
          ] as { id: AITab; label: string }[]
        ).map((tab) => {
          const active = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              onClick={() => setActiveTab(tab.id)}
              className={cn(
                'relative pb-3 text-sm font-medium transition-colors cursor-pointer',
                active
                  ? 'text-primary'
                  : 'text-muted-foreground hover:text-foreground',
              )}
            >
              {tab.label}
              {active && (
                <span className="absolute right-0 bottom-0 left-0 h-0.5 rounded-full bg-primary" />
              )}
            </button>
          );
        })}
      </div>

      {/* Tab 1: Models */}
      {activeTab === 'models' && (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
          {products.map((p) => (
            <Card key={p.id} className="flex flex-col justify-between">
              <CardContent className="flex flex-1 flex-col p-5">
                <div className="flex items-start justify-between gap-2">
                  <ProviderLogo provider="gemini" />
                  <Badge variant="success">Active</Badge>
                </div>

                <h3 className="mt-4 text-base font-semibold text-foreground">{p.name}</h3>
                <p className="mt-1.5 flex-1 text-xs leading-relaxed text-muted-foreground">
                  {p.description}
                </p>

                <div className="mt-4 flex items-center justify-between border-t border-border pt-3">
                  <code className="truncate font-mono text-[11px] text-muted-foreground">
                    {p.model}
                  </code>
                  <span className="shrink-0 text-xs font-semibold text-foreground">
                    {p.price_per_unit_idr === 0 ? 'Free' : `${formatIDR(p.price_per_unit_idr)}/req`}
                  </span>
                </div>
              </CardContent>
            </Card>
          ))}

          {COMING_SOON_MODELS.map((m) => (
            <Card key={m.slug} className="flex flex-col justify-between opacity-75">
              <CardContent className="flex flex-1 flex-col p-5">
                <div className="flex items-start justify-between gap-2">
                  <ProviderLogo provider={m.provider} />
                  <Badge variant="secondary">Coming Soon</Badge>
                </div>

                <h3 className="mt-4 text-base font-semibold text-foreground">{m.name}</h3>
                <p className="mt-1.5 flex-1 text-xs leading-relaxed text-muted-foreground">
                  {m.description}
                </p>

                <div className="mt-4 flex items-center justify-between border-t border-border pt-3">
                  <code className="truncate font-mono text-[11px] text-muted-foreground">
                    {m.model}
                  </code>
                  <span className="shrink-0 text-xs text-muted-foreground">Coming Soon</span>
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      )}

      {/* Tab 2: API Keys */}
      {activeTab === 'keys' && (
        <Card className="overflow-hidden">
          {apiKeys.length === 0 ? (
            <div className="px-6 py-12 text-center">
              <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-xl bg-accent text-primary">
                <KeyRound className="h-5 w-5" />
              </div>
              <p className="mt-3 text-xs text-muted-foreground">
                No API keys yet. Create one to access CloudPod AI models from external apps.
              </p>
              <Button
                size="sm"
                className="mt-4"
                onClick={() => {
                  setCreateKeyError(null);
                  setNewKeyName('');
                  setCreateModalOpen(true);
                }}
              >
                <Plus className="h-4 w-4" />
                Create API Key
              </Button>
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-border bg-muted/60 text-muted-foreground">
                  <tr>
                    <th className="py-3 pl-6 pr-4 font-medium">Name</th>
                    <th className="py-3 pr-4 font-medium">Key Prefix</th>
                    <th className="py-3 pr-4 font-medium">Created</th>
                    <th className="py-3 pr-4 font-medium">Last Used</th>
                    <th className="py-3 pl-4 pr-6 text-right font-medium">Actions</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {apiKeys.map((k) => (
                    <tr key={k.id} className="transition-colors hover:bg-muted/30">
                      <td className="py-3.5 pl-6 pr-4 font-medium text-foreground">{k.name}</td>
                      <td className="py-3.5 pr-4 font-mono text-muted-foreground">
                        {k.key_prefix}••••••••
                      </td>
                      <td className="py-3.5 pr-4 text-muted-foreground">
                        {formatDate(k.created_at)}
                      </td>
                      <td className="py-3.5 pr-4 text-muted-foreground">
                        {formatDate(k.last_used_at)}
                      </td>
                      <td className="py-3.5 pl-4 pr-6 text-right">
                        <div className="flex items-center justify-end gap-2">
                          <Button
                            variant="outline"
                            size="sm"
                            className="h-7 px-2.5 text-xs"
                            onClick={() => openTestModal(newlyCreatedKey ?? undefined)}
                          >
                            <Play className="h-3 w-3" />
                            Test
                          </Button>
                          <Button
                            variant="outline"
                            size="sm"
                            className="h-7 px-2.5 text-xs text-destructive hover:bg-destructive/10 hover:text-destructive"
                            onClick={() => void handleDeleteKey(k)}
                            disabled={deletingKeyId === k.id}
                          >
                            <Trash2 className="h-3 w-3" />
                            {deletingKeyId === k.id ? 'Revoking...' : 'Revoke'}
                          </Button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      )}

      {/* Tab 3: Usage History */}
      {activeTab === 'usage' && (
        <Card className="overflow-hidden">
          {usages.length === 0 ? (
            <div className="px-6 py-12 text-center text-xs text-muted-foreground">
              No AI usage recorded yet. Send a message in Chat or run an API test.
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-border bg-muted/60 text-muted-foreground">
                  <tr>
                    <th className="py-3 pl-6 pr-4 font-medium">Date</th>
                    <th className="py-3 pr-4 font-medium">Model</th>
                    <th className="py-3 pr-4 font-medium">Units</th>
                    <th className="py-3 pr-4 font-medium">Cost</th>
                    <th className="py-3 pl-4 pr-6 font-medium">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {usages.map((u) => (
                    <tr key={u.id} className="transition-colors hover:bg-muted/30">
                      <td className="whitespace-nowrap py-3.5 pl-6 pr-4 text-muted-foreground">
                        {formatDate(u.created_at)}
                      </td>
                      <td className="py-3.5 pr-4 font-medium text-foreground">
                        {u.product_name ?? u.product_slug}
                      </td>
                      <td className="py-3.5 pr-4 text-muted-foreground">{u.units}</td>
                      <td className="whitespace-nowrap py-3.5 pr-4 font-medium text-foreground">
                        {u.charged_amount_idr === 0 ? 'Free' : formatIDR(u.charged_amount_idr)}
                      </td>
                      <td className="py-3.5 pl-4 pr-6">
                        <Badge variant={usageStatusVariant(u.status)}>{u.status}</Badge>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      )}

      {/* Create API Key Modal */}
      {createModalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
          onClick={() => !creatingKey && setCreateModalOpen(false)}
        >
          <Card
            className="w-full max-w-md shadow-xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-border px-6 py-4">
              <h3 className="text-base font-semibold text-foreground">Create API Key</h3>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                onClick={() => setCreateModalOpen(false)}
                disabled={creatingKey}
                aria-label="Close"
              >
                <X className="h-4 w-4" />
              </Button>
            </div>
            <form onSubmit={handleCreateKey} className="space-y-4 p-6">
              <div className="space-y-2">
                <label htmlFor="api-key-name" className="block text-sm font-medium text-foreground">
                  Key Name
                </label>
                <Input
                  id="api-key-name"
                  type="text"
                  required
                  minLength={2}
                  maxLength={80}
                  value={newKeyName}
                  onChange={(e) => setNewKeyName(e.target.value)}
                  placeholder="e.g. n8n Workflow Key"
                  className="bg-card"
                  autoFocus
                />
              </div>

              {createKeyError && <Alert variant="destructive">{createKeyError}</Alert>}

              <div className="flex justify-end gap-2 pt-2">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setCreateModalOpen(false)}
                  disabled={creatingKey}
                >
                  Cancel
                </Button>
                <Button type="submit" disabled={creatingKey}>
                  {creatingKey ? 'Creating...' : 'Create Key'}
                </Button>
              </div>
            </form>
          </Card>
        </div>
      )}

      {/* Test API Modal */}
      {testModalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
          onClick={() => !testingAPI && setTestModalOpen(false)}
        >
          <Card
            className="max-h-[90vh] w-full max-w-2xl overflow-y-auto shadow-xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-border px-6 py-4">
              <h3 className="text-base font-semibold text-foreground">Test AI API</h3>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                onClick={() => setTestModalOpen(false)}
                disabled={testingAPI}
                aria-label="Close"
              >
                <X className="h-4 w-4" />
              </Button>
            </div>

            <form onSubmit={handleRunAPITest} className="space-y-4 p-6">
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div className="space-y-2">
                  <label
                    htmlFor="test-api-key"
                    className="block text-xs font-medium text-foreground"
                  >
                    API Key (Bearer)
                  </label>
                  <Input
                    id="test-api-key"
                    type="password"
                    required
                    value={testApiKey}
                    onChange={(e) => setTestApiKey(e.target.value)}
                    placeholder="cp_live_..."
                    className="bg-card font-mono text-xs"
                  />
                </div>

                <div className="space-y-2">
                  <label className="block text-xs font-medium text-foreground">Model</label>
                  <Select
                    ariaLabel="Select model for API test"
                    value={testModelSlug}
                    options={modelOptions}
                    onChange={setTestModelSlug}
                    className="w-full"
                  />
                </div>
              </div>

              <div className="space-y-2">
                <label
                  htmlFor="test-api-prompt"
                  className="block text-xs font-medium text-foreground"
                >
                  Prompt
                </label>
                <Textarea
                  id="test-api-prompt"
                  rows={3}
                  required
                  value={testPrompt}
                  onChange={(e) => setTestPrompt(e.target.value)}
                  className="bg-card text-sm"
                />
              </div>

              {testError && <Alert variant="destructive">{testError}</Alert>}

              {testResult && (
                <div className="space-y-2 rounded-lg border border-border bg-muted/40 p-4">
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-semibold text-foreground">Response Output</span>
                    <span className="text-muted-foreground">
                      {testResult.usage.units} units ·{' '}
                      {testResult.charged_amount_idr === 0
                        ? 'Free'
                        : formatIDR(testResult.charged_amount_idr)}
                    </span>
                  </div>
                  <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground">
                    {testResult.output_text}
                  </p>
                </div>
              )}

              <div className="space-y-1.5">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-medium text-muted-foreground">cURL Example</span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className="h-7 px-2 text-xs"
                    onClick={() => void handleCopyText(curlSnippet, 'curl')}
                  >
                    {copiedCurl ? (
                      <Check className="h-3 w-3" />
                    ) : (
                      <Copy className="h-3 w-3" />
                    )}
                    {copiedCurl ? 'Copied' : 'Copy'}
                  </Button>
                </div>
                <pre className="overflow-x-auto rounded-lg border border-border bg-muted/50 p-3 font-mono text-[11px] text-foreground">
                  {curlSnippet}
                </pre>
              </div>

              <div className="flex justify-end gap-2 pt-2">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setTestModalOpen(false)}
                  disabled={testingAPI}
                >
                  Close
                </Button>
                <Button type="submit" disabled={testingAPI}>
                  {testingAPI ? (
                    <>
                      <Loader2 className="h-4 w-4 animate-spin" />
                      Running...
                    </>
                  ) : (
                    <>
                      <Play className="h-3.5 w-3.5" />
                      Run API Test
                    </>
                  )}
                </Button>
              </div>
            </form>
          </Card>
        </div>
      )}
    </div>
  );
}
