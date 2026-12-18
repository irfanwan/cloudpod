import { useCallback, useEffect, useState } from 'react';
import { ArrowRight, Box, RefreshCw, Sparkles, Users, Wallet } from 'lucide-react';
import { ApiError, fetchAdminOverview, type AdminOverview } from '../api/client';
import { cn } from '../lib/utils';
import { Alert } from './ui/alert';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from './ui/card';

interface AdminOverviewPanelProps {
  onManageUsers: () => void;
}

const idrFormatter = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  maximumFractionDigits: 0,
});

function formatDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('en-US', {
    month: 'short',
    day: '2-digit',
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

export function AdminOverviewPanel({ onManageUsers }: AdminOverviewPanelProps) {
  const [overview, setOverview] = useState<AdminOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadOverview = useCallback(async (isInitial = false) => {
    if (isInitial) setLoading(true);
    else setRefreshing(true);
    setError(null);
    try {
      const data = await fetchAdminOverview();
      setOverview(data);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load platform overview.');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void loadOverview(true);
  }, [loadOverview]);

  if (loading) {
    return (
      <Card>
        <CardContent className="py-10 text-center text-sm text-muted-foreground">
          Loading platform metrics...
        </CardContent>
      </Card>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Dashboard</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            Monitor platform activity and overall metrics.
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => void loadOverview(false)}
          disabled={refreshing}
        >
          <RefreshCw className={cn('h-3.5 w-3.5', refreshing && 'animate-spin')} />
          {refreshing ? 'Refreshing...' : 'Refresh'}
        </Button>
      </div>

      {error && <Alert variant="destructive">{error}</Alert>}

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card>
          <CardHeader className="flex flex-row items-center justify-between pb-2">
            <CardDescription className="text-xs font-medium">Total Users</CardDescription>
            <Users className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold tracking-tight">
              {overview?.total_users ?? 0}
            </div>
            <button
              type="button"
              onClick={onManageUsers}
              className="mt-2 inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline cursor-pointer"
            >
              Manage users <ArrowRight className="h-3 w-3" />
            </button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row items-center justify-between pb-2">
            <CardDescription className="text-xs font-medium">Total Platform Balance</CardDescription>
            <Wallet className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold tracking-tight">
              {idrFormatter.format(overview?.total_balance_idr ?? 0)}
            </div>
            <p className="mt-2 text-xs text-muted-foreground">Sum of all user wallets</p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row items-center justify-between pb-2">
            <CardDescription className="text-xs font-medium">Running Containers</CardDescription>
            <Box className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold tracking-tight">
              {overview?.running_containers ?? 0}
            </div>
            <p className="mt-2 text-xs text-muted-foreground">Active across all accounts</p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row items-center justify-between pb-2">
            <CardDescription className="text-xs font-medium">Total AI Requests</CardDescription>
            <Sparkles className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold tracking-tight">
              {overview?.total_ai_usages ?? 0}
            </div>
            <p className="mt-2 text-xs text-muted-foreground">Recorded inference calls</p>
          </CardContent>
        </Card>
      </div>

      <Card className="overflow-hidden">
        <CardHeader className="py-4">
          <CardTitle>Recent Platform Transactions</CardTitle>
        </CardHeader>
        {!overview || overview.recent_transactions.length === 0 ? (
          <div className="border-t border-border px-6 py-10 text-center text-xs text-muted-foreground">
            No platform transactions yet.
          </div>
        ) : (
          <div className="overflow-x-auto border-t border-border">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-border bg-muted/60 text-muted-foreground">
                <tr>
                  <th className="py-3 pl-6 pr-4 font-medium">Date</th>
                  <th className="py-3 pr-4 font-medium">User</th>
                  <th className="py-3 pr-4 font-medium">Reference</th>
                  <th className="py-3 pr-4 font-medium">Type</th>
                  <th className="py-3 pr-4 font-medium">Amount</th>
                  <th className="py-3 pl-4 pr-6 font-medium">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {overview.recent_transactions.map((tx) => (
                  <tr key={tx.id} className="transition-colors hover:bg-muted/30">
                    <td className="whitespace-nowrap py-3.5 pl-6 pr-4 text-muted-foreground">
                      {formatDate(tx.created_at)}
                    </td>
                    <td className="py-3.5 pr-4">
                      <div className="font-medium text-foreground">{tx.user_name}</div>
                      <div className="text-muted-foreground">{tx.user_email}</div>
                    </td>
                    <td className="py-3.5 pr-4 font-mono text-foreground">{tx.reference}</td>
                    <td className="py-3.5 pr-4 uppercase text-muted-foreground">{tx.type}</td>
                    <td className="whitespace-nowrap py-3.5 pr-4 font-medium text-foreground">
                      {idrFormatter.format(tx.amount_idr)}
                    </td>
                    <td className="py-3.5 pl-4 pr-6">
                      <Badge variant={statusVariant(tx.status)}>{tx.status}</Badge>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
