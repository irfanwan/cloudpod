import { useCallback, useEffect, useRef, useState } from 'react';
import {
  Check,
  ChevronDown,
  Copy,
  ExternalLink,
  Plus,
  RefreshCw,
  Wallet as WalletIcon,
  X,
} from 'lucide-react';
import {
  ApiError,
  createTopup,
  fetchTopupById,
  fetchTopupOptions,
  fetchWallet,
  fetchWalletTransactions,
  type TopupOptions,
  type TopupResult,
  type Wallet,
  type WalletTransaction,
} from '../api/client';
import { cn } from '../lib/utils';
import { Alert } from './ui/alert';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card, CardContent, CardHeader, CardTitle } from './ui/card';
import { Input } from './ui/input';

interface WalletPanelProps {
  onBalanceUpdated?: (balanceIDR: number) => void;
}

const idrFormatter = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  maximumFractionDigits: 0,
});

function formatIDR(amount: number): string {
  return idrFormatter.format(amount);
}

function formatDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('en-US', {
    month: 'short',
    day: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function statusVariant(status: string): 'success' | 'warning' | 'destructive' | 'secondary' {
  switch (status) {
    case 'succeeded':
      return 'success';
    case 'pending':
      return 'warning';
    case 'failed':
      return 'destructive';
    default:
      return 'secondary';
  }
}

const PAYMENT_METHOD_OPTIONS = [
  { code: 'QRIS', label: 'QRIS', available: true },
  { code: 'VIRTUAL_ACCOUNT', label: 'Virtual Account', available: false },
  { code: 'EWALLET', label: 'E-Wallet', available: false },
  { code: 'CARD', label: 'Credit / Debit Card', available: false },
] as const;

export function WalletPanel({ onBalanceUpdated }: WalletPanelProps) {
  const [wallet, setWallet] = useState<Wallet | null>(null);
  const [transactions, setTransactions] = useState<WalletTransaction[]>([]);
  const [options, setOptions] = useState<TopupOptions | null>(null);

  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Top-Up Modal state
  const [modalOpen, setModalOpen] = useState(false);
  const [amountInput, setAmountInput] = useState<string>('50000');
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const [activeTopup, setActiveTopup] = useState<TopupResult | null>(null);
  const [copiedRef, setCopiedRef] = useState<string | null>(null);
  const [methodDropdownOpen, setMethodDropdownOpen] = useState(false);
  const methodDropdownRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    function handleOutside(e: MouseEvent) {
      if (methodDropdownRef.current && !methodDropdownRef.current.contains(e.target as Node)) {
        setMethodDropdownOpen(false);
      }
    }
    if (methodDropdownOpen) {
      document.addEventListener('mousedown', handleOutside);
    }
    return () => document.removeEventListener('mousedown', handleOutside);
  }, [methodDropdownOpen]);

  const [returnNotice, setReturnNotice] = useState<string | null>(() => {
    const params = new URLSearchParams(window.location.search);
    const status = params.get('topup');
    const ref = params.get('ref');
    if (status === 'returned') {
      return `You returned from the payment page${ref ? ` (${ref})` : ''}. Your balance updates automatically once payment is confirmed.`;
    }
    if (status === 'cancelled') {
      return `Payment was cancelled on the checkout page${ref ? ` (${ref})` : ''}.`;
    }
    return null;
  });

  const loadAll = useCallback(
    async (isInitial = false) => {
      if (isInitial) setLoading(true);
      else setRefreshing(true);
      setError(null);
      try {
        const [w, txs, opts] = await Promise.all([
          fetchWallet(),
          fetchWalletTransactions(50, 0),
          fetchTopupOptions(),
        ]);
        setWallet(w);
        onBalanceUpdated?.(w.balance_idr);
        setTransactions(txs);
        setOptions(opts);
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to load wallet data.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [onBalanceUpdated],
  );

  useEffect(() => {
    void loadAll(true);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Close modal on Escape
  useEffect(() => {
    if (!modalOpen) return;
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        setModalOpen(false);
      }
    }
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [modalOpen]);

  // Auto-poll pending top-up status every 5 seconds
  useEffect(() => {
    if (!activeTopup || activeTopup.transaction.status !== 'pending') {
      return;
    }

    const txId = activeTopup.transaction.id;
    const interval = window.setInterval(async () => {
      try {
        const latest = await fetchTopupById(txId);
        setActiveTopup((prev) => (prev ? { ...prev, transaction: latest } : null));
        if (latest.status !== 'pending') {
          void loadAll(false);
        }
      } catch {
        // Retry on next cycle.
      }
    }, 5000);

    return () => window.clearInterval(interval);
  }, [activeTopup, loadAll]);

  const parsedAmount = Number(amountInput.replace(/\D/g, '')) || 0;
  const minAmount = options?.min_amount_idr ?? 10_000;
  const maxAmount = options?.max_amount_idr ?? 10_000_000;
  const quickAmounts =
    options?.amounts_idr && options.amounts_idr.length > 0
      ? options.amounts_idr.slice(0, 3)
      : [25_000, 50_000, 100_000];

  function openTopupModal() {
    setCreateError(null);
    setActiveTopup(null);
    setModalOpen(true);
  }

  async function handleCreateTopup() {
    setCreateError(null);
    if (parsedAmount < minAmount || parsedAmount > maxAmount) {
      setCreateError(
        `Amount must be between ${formatIDR(minAmount)} and ${formatIDR(maxAmount)}.`,
      );
      return;
    }

    setCreating(true);
    try {
      const res = await createTopup({
        amount_idr: parsedAmount,
        payment_method: 'QRIS',
      });
      setActiveTopup(res);
      void loadAll(false);
    } catch (err) {
      if (err instanceof ApiError) {
        setCreateError(err.message);
      } else if (err instanceof Error) {
        setCreateError(err.message);
      } else {
        setCreateError('Failed to create top-up transaction.');
      }
    } finally {
      setCreating(false);
    }
  }

  async function handleCopy(ref: string) {
    try {
      await navigator.clipboard.writeText(ref);
      setCopiedRef(ref);
      window.setTimeout(() => setCopiedRef(null), 1500);
    } catch {
      // Ignore clipboard errors.
    }
  }

  return (
    <div className="space-y-6">
      {/* Page Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Billing</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            Manage your balance, top-ups, and transaction history.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => void loadAll(false)}
            disabled={refreshing || loading}
          >
            <RefreshCw className={cn('h-3.5 w-3.5', refreshing && 'animate-spin')} />
            {refreshing ? 'Refreshing...' : 'Refresh'}
          </Button>
          <Button size="sm" onClick={openTopupModal}>
            <Plus className="h-4 w-4" />
            Top Up Balance
          </Button>
        </div>
      </div>

      {returnNotice && (
        <Alert variant="info" className="flex flex-wrap items-center justify-between gap-3">
          <span>{returnNotice}</span>
          <div className="flex items-center gap-2">
            <Button size="sm" onClick={() => void loadAll(false)}>
              Refresh Status
            </Button>
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                setReturnNotice(null);
                window.history.replaceState({}, '', window.location.pathname);
              }}
            >
              Dismiss
            </Button>
          </div>
        </Alert>
      )}

      {error && <Alert variant="destructive">{error}</Alert>}

      {/* Single Full-Width Available Balance Card */}
      <Card>
        <CardContent className="flex items-center gap-4 p-6">
          <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-accent text-accent-foreground">
            <WalletIcon className="h-6 w-6" />
          </div>
          <div>
            <p className="text-xs font-medium text-muted-foreground">Available Balance</p>
            <div className="mt-1 text-3xl font-bold tracking-tight text-foreground">
              {loading ? '...' : formatIDR(wallet?.balance_idr ?? 0)}
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Transaction History */}
      <Card className="overflow-hidden">
        <CardHeader>
          <CardTitle>Transaction History</CardTitle>
        </CardHeader>
        {loading ? (
          <div className="border-t border-border py-10 text-center text-sm text-muted-foreground">
            Loading transactions...
          </div>
        ) : transactions.length === 0 ? (
          <div className="border-t border-border px-6 py-10 text-center text-xs text-muted-foreground">
            No transactions yet. Click <strong>Top Up Balance</strong> to add funds.
          </div>
        ) : (
          <div className="overflow-x-auto border-t border-border">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-border bg-muted/60 text-muted-foreground">
                <tr>
                  <th className="py-3 pl-6 pr-4 font-medium">Date</th>
                  <th className="py-3 pr-4 font-medium">Reference</th>
                  <th className="py-3 pr-4 font-medium">Type</th>
                  <th className="py-3 pr-4 font-medium">Amount</th>
                  <th className="py-3 pl-4 pr-6 font-medium">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {transactions.map((tx) => {
                  const isDebit = tx.type === 'purchase';
                  return (
                    <tr key={tx.id} className="transition-colors hover:bg-muted/30">
                      <td className="whitespace-nowrap py-3.5 pl-6 pr-4 text-muted-foreground">
                        {formatDate(tx.created_at)}
                      </td>
                      <td className="py-3.5 pr-4 font-mono text-foreground">{tx.reference}</td>
                      <td className="py-3.5 pr-4 uppercase text-muted-foreground">{tx.type}</td>
                      <td className="whitespace-nowrap py-3.5 pr-4 font-medium text-foreground">
                        {isDebit ? '-' : '+'}
                        {formatIDR(tx.amount_idr)}
                      </td>
                      <td className="py-3.5 pl-4 pr-6">
                        <Badge variant={statusVariant(tx.status)}>{tx.status}</Badge>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {/* Top-Up Modal Dialog */}
      {modalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
          onClick={() => setModalOpen(false)}
        >
          <div
            role="dialog"
            aria-modal="true"
            aria-labelledby="topup-modal-title"
            className="w-full max-w-md rounded-xl border border-border bg-card text-card-foreground shadow-xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-border px-6 py-4">
              <h3 id="topup-modal-title" className="text-base font-semibold text-foreground">
                {activeTopup ? 'Complete Payment' : 'Top Up Balance'}
              </h3>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                onClick={() => setModalOpen(false)}
                aria-label="Close modal"
              >
                <X className="h-4 w-4" />
              </Button>
            </div>

            <div className="p-6">
              {!activeTopup ? (
                <div className="space-y-4">
                  <div className="space-y-1.5">
                    <label htmlFor="topup-amount" className="text-xs font-medium text-foreground">
                      Amount (IDR)
                    </label>
                    <div className="relative">
                      <span className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-xs font-medium text-muted-foreground">
                        Rp
                      </span>
                      <Input
                        id="topup-amount"
                        type="text"
                        inputMode="numeric"
                        autoFocus
                        value={amountInput}
                        onChange={(e) =>
                          setAmountInput(e.target.value.replace(/\D/g, '').slice(0, 8))
                        }
                        placeholder="50000"
                        className="pl-9 font-mono"
                      />
                    </div>
                  </div>

                  <div className="grid grid-cols-3 gap-2">
                    {quickAmounts.map((amt) => {
                      const active = parsedAmount === amt;
                      return (
                        <button
                          key={amt}
                          type="button"
                          onClick={() => setAmountInput(String(amt))}
                          className={cn(
                            'rounded-lg border px-2.5 py-2 text-xs font-medium transition-colors cursor-pointer',
                            active
                              ? 'border-primary bg-accent/50 text-accent-foreground'
                              : 'border-border bg-card text-foreground hover:bg-secondary',
                          )}
                        >
                          {formatIDR(amt)}
                        </button>
                      );
                    })}
                  </div>

                  {/* Payment Method Select */}
                  <div className="space-y-1.5" ref={methodDropdownRef}>
                    <label className="text-xs font-medium text-foreground">Payment Method</label>
                    <div className="relative">
                      <button
                        type="button"
                        onClick={() => setMethodDropdownOpen((prev) => !prev)}
                        className="flex h-9 w-full items-center justify-between rounded-md border border-input bg-card px-3 text-sm text-foreground shadow-xs transition-colors hover:bg-accent/40 cursor-pointer"
                      >
                        <span className="font-medium">QRIS</span>
                        <ChevronDown className="h-4 w-4 text-muted-foreground" />
                      </button>

                      {methodDropdownOpen && (
                        <div className="absolute right-0 left-0 z-50 mt-1.5 overflow-hidden rounded-lg border border-border bg-card p-1 shadow-lg">
                          {PAYMENT_METHOD_OPTIONS.map((opt) => (
                            <button
                              key={opt.code}
                              type="button"
                              disabled={!opt.available}
                              onClick={() => opt.available && setMethodDropdownOpen(false)}
                              className={cn(
                                'flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-2 text-left text-xs transition-colors',
                                opt.available
                                  ? 'bg-accent text-accent-foreground font-medium cursor-pointer'
                                  : 'cursor-not-allowed text-muted-foreground opacity-65',
                              )}
                            >
                              <span>{opt.label}</span>
                              {opt.available ? (
                                <Check className="h-3.5 w-3.5 text-primary" />
                              ) : (
                                <Badge variant="secondary" className="px-1.5 py-0 text-[10px]">
                                  Coming Soon
                                </Badge>
                              )}
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                  </div>

                  {createError && <Alert variant="destructive">{createError}</Alert>}

                  <div className="pt-1">
                    <Button
                      type="button"
                      onClick={() => void handleCreateTopup()}
                      disabled={creating || parsedAmount <= 0}
                      className="w-full"
                    >
                      {creating ? 'Creating payment link...' : 'Continue to Payment'}
                    </Button>
                  </div>
                </div>
              ) : (
                <div className="space-y-4">
                  <div className="rounded-lg border border-border bg-muted/40 p-4 space-y-2">
                    <div className="flex items-center justify-between">
                      <span className="text-xs text-muted-foreground">Status</span>
                      <Badge variant={statusVariant(activeTopup.transaction.status)}>
                        {activeTopup.transaction.status}
                      </Badge>
                    </div>
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-muted-foreground">Amount</span>
                      <span className="font-semibold text-foreground">
                        {formatIDR(activeTopup.transaction.amount_idr)}
                      </span>
                    </div>
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-muted-foreground">Reference</span>
                      <span className="inline-flex items-center gap-1.5 font-mono text-foreground">
                        {activeTopup.transaction.reference}
                        <button
                          type="button"
                          onClick={() => void handleCopy(activeTopup.transaction.reference)}
                          className="text-muted-foreground hover:text-foreground cursor-pointer"
                          title="Copy reference"
                        >
                          {copiedRef === activeTopup.transaction.reference ? (
                            <Check className="h-3.5 w-3.5 text-emerald-500" />
                          ) : (
                            <Copy className="h-3.5 w-3.5" />
                          )}
                        </button>
                      </span>
                    </div>
                    {activeTopup.fee_idr !== undefined && activeTopup.fee_idr > 0 && (
                      <div className="flex items-center justify-between text-xs">
                        <span className="text-muted-foreground">Gateway Fee</span>
                        <span className="text-foreground">{formatIDR(activeTopup.fee_idr)}</span>
                      </div>
                    )}
                  </div>

                  {activeTopup.transaction.status === 'pending' ? (
                    <>
                      {activeTopup.payment_link_url && (
                        <a
                          href={activeTopup.payment_link_url}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="inline-flex h-9 w-full items-center justify-center gap-2 rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:opacity-90"
                        >
                          Open Payment Checkout
                          <ExternalLink className="h-4 w-4" />
                        </a>
                      )}
                      <p className="text-center text-[11px] text-muted-foreground">
                        Automatically checking payment status every 5 seconds...
                      </p>
                    </>
                  ) : (
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => setModalOpen(false)}
                      className="w-full"
                    >
                      Done
                    </Button>
                  )}
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
