import { ArrowRight, Box, Sparkles, Wallet } from 'lucide-react';
import { type WalletTransaction } from '../api/client';
import { type NavSection } from './DashboardLayout';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from './ui/card';

interface OverviewPanelProps {
  balanceIDR: number;
  runningContainers: number;
  totalAIUsages: number;
  recentTransactions: WalletTransaction[];
  onNavigate: (section: NavSection) => void;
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

export function OverviewPanel({
  balanceIDR,
  runningContainers,
  totalAIUsages,
  recentTransactions,
  onNavigate,
}: OverviewPanelProps) {
  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Dashboard</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Overview of your cloud workspace and recent activity.
        </p>
      </div>

      {/* Stat Cards */}
      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <Card>
          <CardHeader className="flex flex-row items-center justify-between pb-2">
            <CardDescription className="text-xs font-medium">Wallet Balance</CardDescription>
            <Wallet className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold tracking-tight">
              {idrFormatter.format(balanceIDR)}
            </div>
            <button
              type="button"
              onClick={() => onNavigate('wallet')}
              className="mt-2 inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground cursor-pointer"
            >
              Top up or view ledger <ArrowRight className="h-3 w-3" />
            </button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row items-center justify-between pb-2">
            <CardDescription className="text-xs font-medium">Active Containers</CardDescription>
            <Box className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold tracking-tight">{runningContainers} running</div>
            <button
              type="button"
              onClick={() => onNavigate('deployments')}
              className="mt-2 inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground cursor-pointer"
            >
              Manage deployments <ArrowRight className="h-3 w-3" />
            </button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row items-center justify-between pb-2">
            <CardDescription className="text-xs font-medium">AI Requests</CardDescription>
            <Sparkles className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold tracking-tight">{totalAIUsages} total</div>
            <button
              type="button"
              onClick={() => onNavigate('ai')}
              className="mt-2 inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground cursor-pointer"
            >
              Open AI Marketplace <ArrowRight className="h-3 w-3" />
            </button>
          </CardContent>
        </Card>
      </div>

      {/* Recent Transactions */}
      <Card className="overflow-hidden">
        <CardHeader className="flex flex-row items-center justify-between py-4">
          <CardTitle>Recent Transactions</CardTitle>
          <Button variant="outline" size="sm" onClick={() => onNavigate('wallet')}>
            View all
            <ArrowRight className="h-3.5 w-3.5" />
          </Button>
        </CardHeader>
        {recentTransactions.length === 0 ? (
          <div className="border-t border-border px-6 py-10 text-center text-xs text-muted-foreground">
            No transactions yet. Create a top-up to fund your wallet.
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
                {recentTransactions.slice(0, 5).map((tx) => (
                  <tr key={tx.id} className="transition-colors hover:bg-muted/30">
                    <td className="whitespace-nowrap py-3.5 pl-6 pr-4 text-muted-foreground">
                      {formatDate(tx.created_at)}
                    </td>
                    <td className="py-3.5 pr-4 font-mono text-foreground">{tx.reference}</td>
                    <td className="py-3.5 pr-4 uppercase text-muted-foreground">{tx.type}</td>
                    <td className="whitespace-nowrap py-3.5 pr-4 font-medium text-foreground">
                      {tx.type === 'purchase' ? '-' : '+'}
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
