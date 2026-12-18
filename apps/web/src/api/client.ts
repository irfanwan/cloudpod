const rawApiBase = import.meta.env.VITE_API_BASE_URL;
export const API_BASE_URL =
  rawApiBase === undefined ? 'http://localhost:8080' : rawApiBase.replace(/\/+$/, '');

export interface HealthResponse {
  status: string;
  service: string;
  environment: string;
  timestamp: string;
}

export interface User {
  id: string;
  name: string;
  email: string;
  role: string;
  created_at: string;
  updated_at?: string;
}

export interface Wallet {
  id: string;
  user_id: string;
  balance_idr: number;
  created_at: string;
  updated_at: string;
}

export interface WalletTransaction {
  id: string;
  wallet_id: string;
  user_id: string;
  type: 'topup' | 'purchase' | 'refund' | 'adjustment' | string;
  status: 'pending' | 'succeeded' | 'failed' | 'cancelled' | string;
  amount_idr: number;
  reference: string;
  provider?: string;
  provider_reference?: string;
  description?: string;
  created_at: string;
  updated_at: string;
}

export interface TopupOptions {
  amounts_idr: number[];
  min_amount_idr?: number;
  max_amount_idr?: number;
  payment_methods: string[];
  integration: string;
}

export interface TopupResult {
  transaction: WalletTransaction;
  integration: string;
  payment_link_url?: string;
  payment_code?: string;
  fee_idr?: number;
  net_amount_idr?: number;
  expires_at?: string;
}

export interface DeploymentTemplate {
  id: string;
  slug: string;
  name: string;
  description: string;
  image: string;
  default_port?: number;
  cpu_limit: number;
  memory_limit_mb: number;
  is_active: boolean;
  coming_soon: boolean;
  starting_price_idr: number;
}

export interface DeploymentPlan {
  slug: string;
  name: string;
  description: string;
  cpu_limit: number;
  memory_limit_mb: number;
  price_idr: number;
  yearly_price_idr: number;
  billing_cycle: string;
}

export interface DeploymentRegion {
  code: string;
  name: string;
  country_code: string;
  available: boolean;
}

export interface DeploymentCatalog {
  templates: DeploymentTemplate[];
  plans: DeploymentPlan[];
  regions: DeploymentRegion[];
}

export interface Deployment {
  id: string;
  user_id: string;
  template_id: string;
  template_slug?: string;
  template_name?: string;
  runtime_id?: string;
  name: string;
  status: 'queued' | 'creating' | 'running' | 'stopped' | 'failed' | string;
  region?: string;
  plan_slug?: string;
  plan_name?: string;
  billing_cycle?: string;
  price_idr?: number;
  cpu_limit?: number;
  memory_limit_mb?: number;
  internal_port?: number;
  public_port?: number;
  access_url?: string;
  expires_at?: string;
  created_at: string;
  updated_at: string;
  stopped_at?: string;
}

export interface AIProduct {
  id: string;
  slug: string;
  name: string;
  description: string;
  provider: string;
  model: string;
  price_per_unit_idr: number;
  is_active: boolean;
}

export interface AIUsage {
  id: string;
  user_id: string;
  product_id: string;
  product_slug?: string;
  product_name?: string;
  status: 'pending' | 'succeeded' | 'failed' | string;
  units: number;
  charged_amount_idr: number;
  provider_request_id?: string;
  created_at: string;
}

export interface ExecuteAIUsageResult {
  usage: AIUsage;
  output_text: string;
  integration: string;
  charged_amount_idr: number;
}

export interface AIChatSession {
  id: string;
  user_id: string;
  product_id: string;
  product_slug?: string;
  product_name?: string;
  title: string;
  created_at: string;
  updated_at: string;
}

export interface AIChatMessage {
  id: string;
  session_id: string;
  role: 'user' | 'assistant' | string;
  content: string;
  charged_amount_idr: number;
  created_at: string;
}

export interface SendAIChatResult {
  session: AIChatSession;
  user_message: AIChatMessage;
  assistant_message: AIChatMessage;
  charged_amount_idr: number;
}

export interface AIAPIKey {
  id: string;
  user_id: string;
  name: string;
  key_prefix: string;
  last_used_at?: string;
  created_at: string;
}

export interface CreateAIAPIKeyResult {
  api_key: AIAPIKey;
  secret_key: string;
}

export interface AdminUserSummary {
  id: string;
  name: string;
  email: string;
  role: 'user' | 'admin' | string;
  is_active: boolean;
  balance_idr: number;
  deployments_count: number;
  created_at: string;
}

export interface AdminRecentTransaction {
  id: string;
  user_name: string;
  user_email: string;
  type: string;
  status: string;
  amount_idr: number;
  reference: string;
  created_at: string;
}

export interface AdminOverview {
  total_users: number;
  total_balance_idr: number;
  running_containers: number;
  total_ai_usages: number;
  recent_transactions: AdminRecentTransaction[];
}

interface ApiErrorPayload {
  error?: {
    code?: string;
    message?: string;
  };
}

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

async function apiRequest<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set('Accept', 'application/json');
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers,
    // Required so the browser sends and receives HTTP-only session cookies.
    credentials: 'include',
  });

  if (!response.ok) {
    let code = 'HTTP_ERROR';
    let message = `Request failed with HTTP ${response.status}`;
    try {
      const payload = (await response.json()) as ApiErrorPayload;
      if (payload.error?.code) code = payload.error.code;
      if (payload.error?.message) message = payload.error.message;
    } catch {
      // Ignore if the response body is not JSON.
    }
    throw new ApiError(response.status, code, message);
  }

  return (await response.json()) as T;
}

export function fetchHealth(signal?: AbortSignal): Promise<HealthResponse> {
  return apiRequest<HealthResponse>('/health', { method: 'GET', signal });
}

export async function fetchMe(signal?: AbortSignal): Promise<User> {
  const data = await apiRequest<{ user: User }>('/api/v1/me', { method: 'GET', signal });
  return data.user;
}

export interface AuthProviders {
  otp: boolean;
  otp_delivery: 'email' | 'dev_log' | string;
  google: boolean;
  turnstile_site_key?: string;
}

export interface RequestOTPResponse {
  status: string;
  delivery: 'email' | 'dev_log' | string;
  expires_in_seconds: number;
}

export function fetchAuthProviders(signal?: AbortSignal): Promise<AuthProviders> {
  return apiRequest<AuthProviders>('/api/v1/auth/providers', { method: 'GET', signal });
}

export function requestEmailOTP(
  email: string,
  turnstileToken?: string,
): Promise<RequestOTPResponse> {
  return apiRequest<RequestOTPResponse>('/api/v1/auth/otp/request', {
    method: 'POST',
    body: JSON.stringify({
      email,
      ...(turnstileToken ? { turnstile_token: turnstileToken } : {}),
    }),
  });
}

export async function verifyEmailOTP(input: {
  email: string;
  code: string;
  name?: string;
}): Promise<User> {
  const data = await apiRequest<{ user: User }>('/api/v1/auth/otp/verify', {
    method: 'POST',
    body: JSON.stringify(input),
  });
  return data.user;
}

export function getGoogleLoginURL(): string {
  return `${API_BASE_URL}/api/v1/auth/google/start`;
}

export async function registerUser(input: {
  name: string;
  email: string;
  password: string;
}): Promise<User> {
  const data = await apiRequest<{ user: User }>('/api/v1/auth/register', {
    method: 'POST',
    body: JSON.stringify(input),
  });
  return data.user;
}

export async function loginUser(input: {
  email: string;
  password: string;
}): Promise<User> {
  const data = await apiRequest<{ user: User }>('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify(input),
  });
  return data.user;
}

export async function logoutUser(): Promise<void> {
  await apiRequest<{ status: string }>('/api/v1/auth/logout', {
    method: 'POST',
  });
}

export async function fetchWallet(signal?: AbortSignal): Promise<Wallet> {
  const data = await apiRequest<{ wallet: Wallet }>('/api/v1/wallet', {
    method: 'GET',
    signal,
  });
  return data.wallet;
}

export async function fetchWalletTransactions(
  limit = 20,
  offset = 0,
  signal?: AbortSignal,
): Promise<WalletTransaction[]> {
  const data = await apiRequest<{ transactions: WalletTransaction[] }>(
    `/api/v1/wallet/transactions?limit=${limit}&offset=${offset}`,
    { method: 'GET', signal },
  );
  return data.transactions;
}

export function fetchTopupOptions(signal?: AbortSignal): Promise<TopupOptions> {
  return apiRequest<TopupOptions>('/api/v1/wallet/topup-options', {
    method: 'GET',
    signal,
  });
}

export function createTopup(input: {
  amount_idr: number;
  payment_method: string;
}): Promise<TopupResult> {
  return apiRequest<TopupResult>('/api/v1/wallet/topups', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function fetchTopupById(
  id: string,
  signal?: AbortSignal,
): Promise<WalletTransaction> {
  const data = await apiRequest<{ transaction: WalletTransaction }>(
    `/api/v1/wallet/topups/${encodeURIComponent(id)}`,
    { method: 'GET', signal },
  );
  return data.transaction;
}

export async function fetchDeploymentCatalog(
  signal?: AbortSignal,
): Promise<DeploymentCatalog> {
  return apiRequest<DeploymentCatalog>('/api/v1/deployment-templates', {
    method: 'GET',
    signal,
  });
}

export async function fetchDeploymentTemplates(
  signal?: AbortSignal,
): Promise<DeploymentTemplate[]> {
  const data = await fetchDeploymentCatalog(signal);
  return data.templates;
}

export async function fetchDeployments(signal?: AbortSignal): Promise<Deployment[]> {
  const data = await apiRequest<{ deployments: Deployment[] }>('/api/v1/deployments', {
    method: 'GET',
    signal,
  });
  return data.deployments;
}

export async function createDeployment(input: {
  template_slug: string;
  name: string;
  plan_slug: string;
  region: string;
  billing_cycle: 'monthly' | 'yearly';
}): Promise<Deployment> {
  const data = await apiRequest<{ deployment: Deployment }>('/api/v1/deployments', {
    method: 'POST',
    body: JSON.stringify(input),
  });
  return data.deployment;
}

export async function startDeployment(id: string): Promise<Deployment> {
  const data = await apiRequest<{ deployment: Deployment }>(
    `/api/v1/deployments/${encodeURIComponent(id)}/start`,
    { method: 'POST' },
  );
  return data.deployment;
}

export async function stopDeployment(id: string): Promise<Deployment> {
  const data = await apiRequest<{ deployment: Deployment }>(
    `/api/v1/deployments/${encodeURIComponent(id)}/stop`,
    { method: 'POST' },
  );
  return data.deployment;
}

export async function deleteDeployment(id: string): Promise<void> {
  await apiRequest<{ deleted: boolean }>(
    `/api/v1/deployments/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  );
}

export function fetchAIProducts(
  signal?: AbortSignal,
): Promise<{ products: AIProduct[]; integration: string }> {
  return apiRequest<{ products: AIProduct[]; integration: string }>('/api/v1/ai/products', {
    method: 'GET',
    signal,
  });
}

export async function fetchAIUsages(signal?: AbortSignal): Promise<AIUsage[]> {
  const data = await apiRequest<{ usages: AIUsage[] }>('/api/v1/ai/usage', {
    method: 'GET',
    signal,
  });
  return data.usages;
}

export async function fetchAIChatSessions(signal?: AbortSignal): Promise<AIChatSession[]> {
  const data = await apiRequest<{ sessions: AIChatSession[] }>('/api/v1/ai/chats', {
    method: 'GET',
    signal,
  });
  return data.sessions;
}

export function fetchAIChatSession(
  id: string,
  signal?: AbortSignal,
): Promise<{ session: AIChatSession; messages: AIChatMessage[] }> {
  return apiRequest<{ session: AIChatSession; messages: AIChatMessage[] }>(
    `/api/v1/ai/chats/${encodeURIComponent(id)}`,
    { method: 'GET', signal },
  );
}

export function sendAIChatMessage(input: {
  session_id?: string;
  product_slug: string;
  message: string;
}): Promise<SendAIChatResult> {
  return apiRequest<SendAIChatResult>('/api/v1/ai/chats/send', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function deleteAIChatSession(id: string): Promise<void> {
  await apiRequest<{ deleted: boolean }>(`/api/v1/ai/chats/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

export async function fetchAIAPIKeys(signal?: AbortSignal): Promise<AIAPIKey[]> {
  const data = await apiRequest<{ api_keys: AIAPIKey[] }>('/api/v1/ai/keys', {
    method: 'GET',
    signal,
  });
  return data.api_keys;
}

export function createAIAPIKey(name: string): Promise<CreateAIAPIKeyResult> {
  return apiRequest<CreateAIAPIKeyResult>('/api/v1/ai/keys', {
    method: 'POST',
    body: JSON.stringify({ name }),
  });
}

export async function deleteAIAPIKey(id: string): Promise<void> {
  await apiRequest<{ deleted: boolean }>(`/api/v1/ai/keys/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

export async function testExternalAIAPI(input: {
  api_key: string;
  product_slug: string;
  prompt: string;
}): Promise<ExecuteAIUsageResult> {
  const res = await fetch(`${API_BASE_URL}/api/v1/ai/external/chat`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      Authorization: `Bearer ${input.api_key}`,
    },
    body: JSON.stringify({
      product_slug: input.product_slug,
      prompt: input.prompt,
    }),
  });
  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = null;
    }
  }
  if (!res.ok) {
    const errObj =
      parsed && typeof parsed === 'object' && 'error' in parsed
        ? (parsed as { error?: { code?: string; message?: string } }).error
        : undefined;
    throw new ApiError(
      res.status,
      errObj?.code ?? 'REQUEST_FAILED',
      errObj?.message ?? `Request failed (${res.status})`,
    );
  }
  return parsed as ExecuteAIUsageResult;
}

export function executeAIUsage(input: {
  product_slug: string;
  prompt: string;
}): Promise<ExecuteAIUsageResult> {
  return apiRequest<ExecuteAIUsageResult>('/api/v1/ai/usage', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export function fetchAdminOverview(signal?: AbortSignal): Promise<AdminOverview> {
  return apiRequest<AdminOverview>('/api/v1/admin/overview', {
    method: 'GET',
    signal,
  });
}

export async function fetchAdminUsers(signal?: AbortSignal): Promise<AdminUserSummary[]> {
  const data = await apiRequest<{ users: AdminUserSummary[] }>('/api/v1/admin/users', {
    method: 'GET',
    signal,
  });
  return data.users;
}

export async function updateAdminUserRole(
  id: string,
  role: 'user' | 'admin',
): Promise<AdminUserSummary> {
  const data = await apiRequest<{ user: AdminUserSummary }>(
    `/api/v1/admin/users/${encodeURIComponent(id)}/role`,
    {
      method: 'PATCH',
      body: JSON.stringify({ role }),
    },
  );
  return data.user;
}

export async function updateAdminUserStatus(
  id: string,
  is_active: boolean,
): Promise<AdminUserSummary> {
  const data = await apiRequest<{ user: AdminUserSummary }>(
    `/api/v1/admin/users/${encodeURIComponent(id)}/status`,
    {
      method: 'PATCH',
      body: JSON.stringify({ is_active }),
    },
  );
  return data.user;
}

export async function deleteAdminUser(id: string): Promise<void> {
  await apiRequest<{ status: string }>(`/api/v1/admin/users/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}
