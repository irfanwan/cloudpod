import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import {
  ArrowUp,
  Check,
  ChevronDown,
  Loader2,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  Search,
  Sparkles,
  Trash2,
  X,
} from 'lucide-react';
import {
  ApiError,
  deleteAIChatSession,
  fetchAIChatSession,
  fetchAIChatSessions,
  fetchAIProducts,
  fetchWallet,
  sendAIChatMessage,
  type AIChatMessage,
  type AIChatSession,
  type AIProduct,
  type Wallet,
} from '../api/client';
import { cn } from '../lib/utils';
import { Alert } from './ui/alert';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Input } from './ui/input';

interface AIChatPanelProps {
  onBalanceUpdated?: () => void;
}

const idrFormatter = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  maximumFractionDigits: 0,
});

function formatIDR(amount: number): string {
  return idrFormatter.format(amount);
}

function formatTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' });
}

const STARTER_PROMPTS = [
  'Explain how Docker containers isolate applications in simple terms.',
  'Give me a clean Go HTTP middleware example for request logging.',
  'Help me draft a concise weekly engineering progress update.',
];

const COMING_SOON_MODELS = [
  { slug: 'gpt-4o', name: 'GPT-4o', provider: 'openai' as const },
  { slug: 'claude-sonnet', name: 'Claude Sonnet', provider: 'anthropic' as const },
];

function ProviderLogo({
  provider,
  className = 'h-4 w-4',
}: {
  provider: 'gemini' | 'openai' | 'anthropic';
  className?: string;
}) {
  if (provider === 'openai') {
    return (
      <svg viewBox="0 0 24 24" fill="none" className={cn(className, 'shrink-0')} aria-hidden="true">
        <path
          d="M12 2.75a4.5 4.5 0 0 1 4.27 3.1 4.5 4.5 0 0 1 3.48 4.38 4.5 4.5 0 0 1-1.95 3.72 4.5 4.5 0 0 1-2.55 6.8 4.5 4.5 0 0 1-4.8-1.37 4.5 4.5 0 0 1-6.2-1.95 4.5 4.5 0 0 1-.4-4.38 4.5 4.5 0 0 1 1.95-6.93 4.5 4.5 0 0 1 4.2-3.37Z"
          stroke="currentColor"
          strokeWidth="1.75"
          strokeLinejoin="round"
        />
        <circle cx="12" cy="12" r="2.25" stroke="currentColor" strokeWidth="1.75" />
      </svg>
    );
  }

  if (provider === 'anthropic') {
    return (
      <svg
        viewBox="0 0 24 24"
        fill="none"
        className={cn(className, 'shrink-0 text-[#D97757]')}
        aria-hidden="true"
      >
        <path
          d="M12 3v18M3 12h18M5.64 5.64l12.72 12.72M18.36 5.64 5.64 18.36"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
        />
      </svg>
    );
  }

  // Gemini 4-point star
  return (
    <svg
      viewBox="0 0 24 24"
      fill="currentColor"
      className={cn(className, 'shrink-0 text-[#4285F4]')}
      aria-hidden="true"
    >
      <path d="M12 2C12.8 7.2 16.8 11.2 22 12C16.8 12.8 12.8 16.8 12 22C11.2 16.8 7.2 12.8 2 12C7.2 11.2 11.2 7.2 12 2Z" />
    </svg>
  );
}

export function AIChatPanel({ onBalanceUpdated }: AIChatPanelProps) {
  const [products, setProducts] = useState<AIProduct[]>([]);
  const [selectedProductSlug, setSelectedProductSlug] = useState('');
  const [sessions, setSessions] = useState<AIChatSession[]>([]);
  const [activeSessionId, setActiveSessionId] = useState<string | null>(null);
  const [messages, setMessages] = useState<AIChatMessage[]>([]);
  const [wallet, setWallet] = useState<Wallet | null>(null);

  const [historySearch, setHistorySearch] = useState('');
  const [inputText, setInputText] = useState('');
  const [loading, setLoading] = useState(true);
  const [loadingMessages, setLoadingMessages] = useState(false);
  const [sending, setSending] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const [historyOpen, setHistoryOpen] = useState(true);
  const [mobileHistoryOpen, setMobileHistoryOpen] = useState(false);
  const [modelMenuOpen, setModelMenuOpen] = useState(false);

  const messagesEndRef = useRef<HTMLDivElement | null>(null);
  const modelMenuRef = useRef<HTMLDivElement | null>(null);

  const loadInitial = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [prodRes, sessList, w] = await Promise.all([
        fetchAIProducts(),
        fetchAIChatSessions(),
        fetchWallet(),
      ]);
      setProducts(prodRes.products ?? []);
      setSessions(sessList ?? []);
      setWallet(w);
      if (prodRes.products?.length) {
        setSelectedProductSlug((prev) =>
          prodRes.products.some((p) => p.slug === prev) ? prev : prodRes.products[0].slug,
        );
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load AI Chat.');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadInitial();
  }, [loadInitial]);

  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages, sending]);

  useEffect(() => {
    function handleOutsideClick(e: MouseEvent) {
      if (modelMenuRef.current && !modelMenuRef.current.contains(e.target as Node)) {
        setModelMenuOpen(false);
      }
    }
    if (modelMenuOpen) {
      document.addEventListener('mousedown', handleOutsideClick);
    }
    return () => document.removeEventListener('mousedown', handleOutsideClick);
  }, [modelMenuOpen]);

  const filteredSessions = useMemo(() => {
    const q = historySearch.trim().toLowerCase();
    if (!q) return sessions;
    return sessions.filter((s) => s.title.toLowerCase().includes(q));
  }, [sessions, historySearch]);

  const selectedProduct = useMemo(
    () => products.find((p) => p.slug === selectedProductSlug) ?? products[0] ?? null,
    [products, selectedProductSlug],
  );

  const insufficientBalance =
    wallet !== null &&
    selectedProduct !== null &&
    selectedProduct.price_per_unit_idr > 0 &&
    wallet.balance_idr < selectedProduct.price_per_unit_idr;

  async function handleSelectSession(session: AIChatSession) {
    setActiveSessionId(session.id);
    setMobileHistoryOpen(false);
    setError(null);
    setLoadingMessages(true);
    try {
      const data = await fetchAIChatSession(session.id);
      setMessages(data.messages ?? []);
      if (data.session.product_slug && products.some((p) => p.slug === data.session.product_slug)) {
        setSelectedProductSlug(data.session.product_slug);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load conversation.');
    } finally {
      setLoadingMessages(false);
    }
  }

  function handleNewChat() {
    setActiveSessionId(null);
    setMessages([]);
    setError(null);
    setMobileHistoryOpen(false);
  }

  async function handleDeleteSession(e: React.MouseEvent, sessionId: string) {
    e.stopPropagation();
    setDeletingId(sessionId);
    setError(null);
    try {
      await deleteAIChatSession(sessionId);
      setSessions((prev) => prev.filter((s) => s.id !== sessionId));
      if (activeSessionId === sessionId) {
        setActiveSessionId(null);
        setMessages([]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete conversation.');
    } finally {
      setDeletingId(null);
    }
  }

  async function submitMessage(rawText?: string) {
    const text = (rawText ?? inputText).trim();
    if (!text || !selectedProduct || sending) return;
    if (insufficientBalance) {
      setError('Insufficient wallet balance for this model. Switch to a free model or top up.');
      return;
    }

    setError(null);
    setSending(true);
    setInputText('');

    const optimisticId = `temp-${Date.now()}`;
    const optimisticUserMsg: AIChatMessage = {
      id: optimisticId,
      session_id: activeSessionId ?? 'pending',
      role: 'user',
      content: text,
      charged_amount_idr: 0,
      created_at: new Date().toISOString(),
    };
    setMessages((prev) => [...prev, optimisticUserMsg]);

    try {
      const res = await sendAIChatMessage({
        session_id: activeSessionId ?? undefined,
        product_slug: selectedProduct.slug,
        message: text,
      });

      setActiveSessionId(res.session.id);
      setMessages((prev) => [
        ...prev.filter((m) => m.id !== optimisticId),
        res.user_message,
        res.assistant_message,
      ]);

      setSessions((prev) => {
        const without = prev.filter((s) => s.id !== res.session.id);
        return [res.session, ...without];
      });

      if (res.charged_amount_idr > 0) {
        setWallet((prev) =>
          prev
            ? { ...prev, balance_idr: Math.max(0, prev.balance_idr - res.charged_amount_idr) }
            : prev,
        );
        onBalanceUpdated?.();
      }
    } catch (err) {
      setMessages((prev) => prev.filter((m) => m.id !== optimisticId));
      setInputText(text);
      if (err instanceof ApiError) {
        setError(err.message);
      } else if (err instanceof Error) {
        setError(err.message);
      } else {
        setError('Failed to send message.');
      }
    } finally {
      setSending(false);
    }
  }

  function handleKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      void submitMessage();
    }
  }

  if (loading) {
    return (
      <div className="flex h-full w-full items-center justify-center bg-card text-sm text-muted-foreground">
        Loading AI Chat...
      </div>
    );
  }

  const renderHistoryContent = (isMobile: boolean) => (
    <div className="flex h-full flex-col bg-card">
      <div className="shrink-0 space-y-2.5 border-b border-border p-3">
        {isMobile ? (
          <div className="flex items-center gap-2">
            <Button type="button" className="flex-1" size="sm" onClick={handleNewChat}>
              <Plus className="h-4 w-4" />
              New Chat
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="h-8 w-8 shrink-0"
              onClick={() => setMobileHistoryOpen(false)}
              aria-label="Close chat sidebar"
            >
              <X className="h-4 w-4" />
            </Button>
          </div>
        ) : (
          <Button type="button" className="w-full" size="sm" onClick={handleNewChat}>
            <Plus className="h-4 w-4" />
            New Chat
          </Button>
        )}

        <div className="relative">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="text"
            value={historySearch}
            onChange={(e) => setHistorySearch(e.target.value)}
            placeholder="Search chats..."
            className="h-8 bg-card pl-8 text-xs"
          />
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto p-2">
        {filteredSessions.length === 0 ? (
          <div className="px-3 py-8 text-center text-xs text-muted-foreground">
            {sessions.length === 0 ? 'No chat history yet.' : 'No matching chats.'}
          </div>
        ) : (
          <div className="space-y-0.5">
            {filteredSessions.map((sess) => {
              const active = activeSessionId === sess.id;
              return (
                <div
                  key={sess.id}
                  onClick={() => void handleSelectSession(sess)}
                  role="button"
                  tabIndex={0}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      void handleSelectSession(sess);
                    }
                  }}
                  className={cn(
                    'group flex items-center justify-between gap-2 rounded-lg px-3 py-2 text-xs transition-colors cursor-pointer',
                    active
                      ? 'bg-accent text-accent-foreground font-medium'
                      : 'text-muted-foreground hover:bg-secondary hover:text-foreground',
                  )}
                >
                  <span className="min-w-0 flex-1 truncate">{sess.title}</span>
                  <button
                    type="button"
                    onClick={(e) => void handleDeleteSession(e, sess.id)}
                    disabled={deletingId === sess.id}
                    aria-label="Delete chat"
                    className={cn(
                      'shrink-0 rounded p-1 text-muted-foreground transition-opacity hover:bg-destructive/10 hover:text-destructive cursor-pointer',
                      active ? 'opacity-100' : 'opacity-0 group-hover:opacity-100',
                    )}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );

  return (
    <div className="relative flex h-full w-full overflow-hidden bg-card">
      {/* Fixed White Desktop Chat History Sidebar */}
      {historyOpen && (
        <aside className="hidden h-full w-64 shrink-0 border-r border-border bg-card md:block">
          {renderHistoryContent(false)}
        </aside>
      )}

      {/* Mobile Chat History Drawer */}
      {mobileHistoryOpen && (
        <div className="absolute inset-0 z-30 flex md:hidden">
          <div className="relative z-10 h-full w-64 border-r border-border bg-card shadow-lg">
            {renderHistoryContent(true)}
          </div>
          <div className="flex-1 bg-black/40" onClick={() => setMobileHistoryOpen(false)} />
        </div>
      )}

      {/* Main Chat Canvas (Top bar & Composer fixed; only Messages scroll) */}
      <div className="flex h-full min-h-0 min-w-0 flex-1 flex-col bg-card">
        {/* Fixed Top Bar (Collapse toggle outside sidebar + Balance) */}
        <div className="flex shrink-0 items-center justify-between gap-3 bg-card px-4 py-2.5">
          <div className="flex items-center gap-2">
            {/* Mobile drawer open */}
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="h-8 w-8 md:hidden"
              onClick={() => setMobileHistoryOpen(true)}
              aria-label="Open chat sidebar"
            >
              <PanelLeftOpen className="h-4 w-4" />
            </Button>

            {/* Desktop collapse/expand outside sidebar */}
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="hidden h-8 w-8 md:inline-flex"
              onClick={() => setHistoryOpen((prev) => !prev)}
              aria-label={historyOpen ? 'Collapse chat sidebar' : 'Expand chat sidebar'}
              title={historyOpen ? 'Collapse chat sidebar' : 'Expand chat sidebar'}
            >
              {historyOpen ? (
                <PanelLeftClose className="h-4 w-4" />
              ) : (
                <PanelLeftOpen className="h-4 w-4" />
              )}
            </Button>
          </div>

          {wallet && (
            <div className="text-xs text-muted-foreground">
              Balance:{' '}
              <span className="font-semibold text-foreground">
                {formatIDR(wallet.balance_idr)}
              </span>
            </div>
          )}
        </div>

        {/* Scrollable Messages Area */}
        <div className="min-h-0 flex-1 overflow-y-auto px-4 pb-6 pt-2 sm:px-6">
          {loadingMessages ? (
            <div className="flex h-full items-center justify-center text-sm text-muted-foreground">
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              Loading conversation...
            </div>
          ) : messages.length === 0 ? (
            <div className="mx-auto flex h-full max-w-2xl flex-col items-center justify-center text-center">
              <div className="flex h-11 w-11 items-center justify-center rounded-2xl bg-accent text-primary">
                <Sparkles className="h-5 w-5" />
              </div>
              <h2 className="mt-4 text-xl font-semibold tracking-tight text-foreground">
                How can I help you today?
              </h2>
              <p className="mt-1 text-xs text-muted-foreground">
                Start a conversation below. Your chats are saved automatically.
              </p>

              <div className="mt-6 grid w-full grid-cols-1 gap-2 sm:grid-cols-3">
                {STARTER_PROMPTS.map((prompt) => (
                  <button
                    key={prompt}
                    type="button"
                    onClick={() => void submitMessage(prompt)}
                    disabled={sending || insufficientBalance}
                    className="rounded-xl border border-border bg-background p-3 text-left text-xs leading-relaxed text-muted-foreground transition-colors hover:border-primary/50 hover:bg-accent/40 hover:text-foreground cursor-pointer disabled:opacity-50"
                  >
                    {prompt}
                  </button>
                ))}
              </div>
            </div>
          ) : (
            <div className="mx-auto max-w-3xl space-y-6">
              {messages.map((msg) => {
                const isUser = msg.role === 'user';
                if (isUser) {
                  return (
                    <div key={msg.id} className="flex justify-end">
                      <div className="max-w-[80%] rounded-2xl rounded-br-sm bg-primary px-4 py-2.5 text-sm leading-relaxed text-primary-foreground whitespace-pre-wrap break-words">
                        {msg.content}
                      </div>
                    </div>
                  );
                }

                return (
                  <div key={msg.id} className="space-y-1.5">
                    <div className="text-sm leading-7 text-foreground whitespace-pre-wrap break-words">
                      {msg.content}
                    </div>
                    <div className="text-[11px] text-muted-foreground">
                      {formatTime(msg.created_at)}
                      {' · '}
                      {msg.charged_amount_idr > 0 ? formatIDR(msg.charged_amount_idr) : 'Free'}
                    </div>
                  </div>
                );
              })}

              {sending && (
                <div className="inline-flex items-center gap-2 text-sm text-muted-foreground">
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  Thinking...
                </div>
              )}

              <div ref={messagesEndRef} />
            </div>
          )}
        </div>

        {/* Fixed Bottom Composer with Branded Model Selector & ArrowUp Send */}
        <div className="shrink-0 bg-card px-4 pb-4 pt-2 sm:px-6">
          <div className="mx-auto max-w-3xl space-y-2">
            {error && <Alert variant="destructive">{error}</Alert>}

            <div className="rounded-2xl border border-border bg-background px-3.5 pb-2.5 pt-3 shadow-xs transition-colors focus-within:border-primary">
              <textarea
                rows={1}
                value={inputText}
                onChange={(e) => setInputText(e.target.value)}
                onKeyDown={handleKeyDown}
                placeholder="Ask anything..."
                disabled={sending || !selectedProduct}
                className="max-h-40 min-h-[36px] w-full resize-none bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
              />

              <div className="mt-2 flex items-center justify-between gap-2">
                {/* Branded Model Picker (opens upward) */}
                <div ref={modelMenuRef} className="relative">
                  <button
                    type="button"
                    onClick={() => setModelMenuOpen((prev) => !prev)}
                    className="inline-flex h-8 items-center gap-2 rounded-lg border border-border bg-card px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-accent/50 cursor-pointer"
                  >
                    <ProviderLogo provider="gemini" className="h-3.5 w-3.5" />
                    <span className="max-w-[180px] truncate sm:max-w-[220px]">
                      {selectedProduct ? selectedProduct.name : 'Select model'}
                    </span>
                    {selectedProduct && (
                      <span className="text-[11px] text-muted-foreground">
                        {selectedProduct.price_per_unit_idr === 0
                          ? 'Free'
                          : formatIDR(selectedProduct.price_per_unit_idr)}
                      </span>
                    )}
                    <ChevronDown className="h-3.5 w-3.5 text-muted-foreground" />
                  </button>

                  {modelMenuOpen && (
                    <div className="absolute bottom-full left-0 z-40 mb-2 w-72 overflow-hidden rounded-xl border border-border bg-card p-1.5 shadow-lg">
                      <div className="px-2.5 py-1.5 text-[11px] font-medium text-muted-foreground">
                        Available Models
                      </div>
                      <div className="space-y-0.5">
                        {products.map((p) => {
                          const isSelected = selectedProduct?.slug === p.slug;
                          return (
                            <button
                              key={p.id}
                              type="button"
                              onClick={() => {
                                setSelectedProductSlug(p.slug);
                                setModelMenuOpen(false);
                              }}
                              className={cn(
                                'flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-xs transition-colors cursor-pointer',
                                isSelected
                                  ? 'bg-accent text-accent-foreground font-medium'
                                  : 'text-foreground hover:bg-secondary',
                              )}
                            >
                              <div className="flex min-w-0 items-center gap-2">
                                <ProviderLogo provider="gemini" className="h-4 w-4" />
                                <span className="truncate">{p.name}</span>
                              </div>
                              <div className="flex shrink-0 items-center gap-1.5">
                                <span className="text-[11px] text-muted-foreground">
                                  {p.price_per_unit_idr === 0
                                    ? 'Free'
                                    : formatIDR(p.price_per_unit_idr)}
                                </span>
                                {isSelected && <Check className="h-3.5 w-3.5 text-primary" />}
                              </div>
                            </button>
                          );
                        })}
                      </div>

                      <div className="my-1.5 border-t border-border" />

                      <div className="space-y-0.5">
                        {COMING_SOON_MODELS.map((m) => (
                          <div
                            key={m.slug}
                            className="flex w-full cursor-not-allowed items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-xs text-muted-foreground opacity-65"
                          >
                            <div className="flex min-w-0 items-center gap-2">
                              <ProviderLogo provider={m.provider} className="h-4 w-4" />
                              <span className="truncate">{m.name}</span>
                            </div>
                            <Badge variant="secondary" className="px-1.5 py-0 text-[10px]">
                              Coming Soon
                            </Badge>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </div>

                <Button
                  type="button"
                  size="icon"
                  className="h-8 w-8 shrink-0 rounded-full"
                  onClick={() => void submitMessage()}
                  disabled={sending || !inputText.trim() || !selectedProduct || insufficientBalance}
                  aria-label="Send message"
                >
                  {sending ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <ArrowUp className="h-4 w-4" />
                  )}
                </Button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
