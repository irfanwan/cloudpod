import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronLeft,
  ChevronRight,
  RefreshCw,
  Search,
  Trash2,
  UserCheck,
  UserX,
} from 'lucide-react';
import {
  ApiError,
  deleteAdminUser,
  fetchAdminUsers,
  updateAdminUserStatus,
  type AdminUserSummary,
} from '../api/client';
import { cn } from '../lib/utils';
import { Alert } from './ui/alert';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Input } from './ui/input';
import { Select, type SelectOption } from './ui/select';

interface AdminUsersPanelProps {
  currentUserId: string;
}

type StatusFilter = 'all' | 'active' | 'inactive';
type SortField = 'name' | 'balance_idr' | 'deployments_count' | 'created_at';
type SortDir = 'asc' | 'desc';

const STATUS_OPTIONS: SelectOption<StatusFilter>[] = [
  { value: 'all', label: 'All Status' },
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
];

const PAGE_SIZE_OPTIONS: SelectOption<string>[] = [
  { value: '10', label: '10' },
  { value: '25', label: '25' },
  { value: '50', label: '50' },
  { value: '100', label: '100' },
];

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
    year: 'numeric',
  });
}

function getPageNumbers(current: number, total: number): (number | 'ellipsis')[] {
  if (total <= 5) {
    return Array.from({ length: total }, (_, i) => i + 1);
  }
  const pages: (number | 'ellipsis')[] = [1];
  const start = Math.max(2, current - 1);
  const end = Math.min(total - 1, current + 1);
  if (start > 2) pages.push('ellipsis');
  for (let p = start; p <= end; p++) pages.push(p);
  if (end < total - 1) pages.push('ellipsis');
  pages.push(total);
  return pages;
}

export function AdminUsersPanel({ currentUserId }: AdminUsersPanelProps) {
  const [users, setUsers] = useState<AdminUserSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [sortField, setSortField] = useState<SortField>('created_at');
  const [sortDir, setSortDir] = useState<SortDir>('desc');
  const [pageSize, setPageSize] = useState<number>(10);
  const [page, setPage] = useState(1);

  const loadUsers = useCallback(async (isInitial = false) => {
    if (isInitial) setLoading(true);
    else setRefreshing(true);
    setError(null);
    try {
      const list = await fetchAdminUsers();
      setUsers(list);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load users.');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void loadUsers(true);
  }, [loadUsers]);

  function handleSort(field: SortField) {
    if (sortField === field) {
      setSortDir((prev) => (prev === 'asc' ? 'desc' : 'asc'));
    } else {
      setSortField(field);
      setSortDir(field === 'name' ? 'asc' : 'desc');
    }
  }

  function renderSortIcon(field: SortField) {
    if (sortField !== field) {
      return <ArrowUpDown className="h-3.5 w-3.5 opacity-45" />;
    }
    return sortDir === 'asc' ? (
      <ArrowUp className="h-3.5 w-3.5 text-primary" />
    ) : (
      <ArrowDown className="h-3.5 w-3.5 text-primary" />
    );
  }

  const filteredUsers = useMemo(() => {
    const q = search.trim().toLowerCase();

    const filtered = users.filter((u) => {
      if (statusFilter === 'active' && !u.is_active) return false;
      if (statusFilter === 'inactive' && u.is_active) return false;
      if (q && !u.name.toLowerCase().includes(q) && !u.email.toLowerCase().includes(q)) {
        return false;
      }
      return true;
    });

    const mult = sortDir === 'asc' ? 1 : -1;
    return [...filtered].sort((a, b) => {
      switch (sortField) {
        case 'name':
          return a.name.localeCompare(b.name) * mult;
        case 'balance_idr':
          return (a.balance_idr - b.balance_idr) * mult;
        case 'deployments_count':
          return (a.deployments_count - b.deployments_count) * mult;
        case 'created_at':
        default:
          return (new Date(a.created_at).getTime() - new Date(b.created_at).getTime()) * mult;
      }
    });
  }, [users, search, statusFilter, sortField, sortDir]);

  const totalPages = Math.max(1, Math.ceil(filteredUsers.length / pageSize));
  const currentPage = Math.min(page, totalPages);

  useEffect(() => {
    setPage(1);
  }, [search, statusFilter, sortField, sortDir, pageSize]);

  const paginatedUsers = useMemo(() => {
    const start = (currentPage - 1) * pageSize;
    return filteredUsers.slice(start, start + pageSize);
  }, [filteredUsers, currentPage, pageSize]);

  async function handleToggleStatus(u: AdminUserSummary) {
    const nextActive = !u.is_active;
    if (!nextActive) {
      const confirmed = window.confirm(
        `Deactivate "${u.name}" (${u.email})? Their active sessions will be revoked immediately.`,
      );
      if (!confirmed) return;
    }

    setBusyId(u.id);
    setError(null);
    try {
      await updateAdminUserStatus(u.id, nextActive);
      await loadUsers(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update user status.');
    } finally {
      setBusyId(null);
    }
  }

  async function handleDelete(u: AdminUserSummary) {
    const confirmed = window.confirm(
      `Delete user "${u.name}" (${u.email}) and all of their wallet, deployment, and AI usage records? This action cannot be undone.`,
    );
    if (!confirmed) return;

    setBusyId(u.id);
    setError(null);
    try {
      await deleteAdminUser(u.id);
      await loadUsers(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete user.');
    } finally {
      setBusyId(null);
    }
  }

  const startIdx = filteredUsers.length === 0 ? 0 : (currentPage - 1) * pageSize + 1;
  const endIdx = Math.min(currentPage * pageSize, filteredUsers.length);
  const pageNumbers = getPageNumbers(currentPage, totalPages);

  return (
    <div className="space-y-6">
      {/* Page Header (outside card) */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Users</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            Manage registered accounts and user access.
          </p>
        </div>

        <Button
          variant="outline"
          size="sm"
          onClick={() => void loadUsers(false)}
          disabled={refreshing || loading}
        >
          <RefreshCw className={cn('h-3.5 w-3.5', refreshing && 'animate-spin')} />
          {refreshing ? 'Refreshing...' : 'Refresh'}
        </Button>
      </div>

      {error && <Alert variant="destructive">{error}</Alert>}

      <Card>
        {/* Toolbar: Compact Search + shadcn-style Status Select right next to it */}
        <div className="flex flex-wrap items-center gap-2.5 px-6 py-4">
          <div className="relative w-full sm:w-64">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search name or email..."
              className="pl-9"
            />
          </div>

          <Select
            ariaLabel="Filter by status"
            value={statusFilter}
            options={STATUS_OPTIONS}
            onChange={setStatusFilter}
            className="w-36"
          />
        </div>

        {/* Full-bleed Table */}
        {loading ? (
          <div className="border-t border-border py-12 text-center text-sm text-muted-foreground">
            Loading users...
          </div>
        ) : paginatedUsers.length === 0 ? (
          <div className="border-t border-border px-6 py-12 text-center text-xs text-muted-foreground">
            No users match the current search or filter.
          </div>
        ) : (
          <div className="overflow-x-auto border-t border-border">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-border bg-muted/60 text-muted-foreground">
                <tr>
                  <th className="py-3 pl-6 pr-4 font-medium">
                    <button
                      type="button"
                      onClick={() => handleSort('name')}
                      className="inline-flex items-center gap-1.5 hover:text-foreground cursor-pointer"
                    >
                      User
                      {renderSortIcon('name')}
                    </button>
                  </th>
                  <th className="py-3 pr-4 font-medium">Status</th>
                  <th className="py-3 pr-4 font-medium">
                    <button
                      type="button"
                      onClick={() => handleSort('balance_idr')}
                      className="inline-flex items-center gap-1.5 hover:text-foreground cursor-pointer"
                    >
                      Balance
                      {renderSortIcon('balance_idr')}
                    </button>
                  </th>
                  <th className="py-3 pr-4 font-medium">
                    <button
                      type="button"
                      onClick={() => handleSort('deployments_count')}
                      className="inline-flex items-center gap-1.5 hover:text-foreground cursor-pointer"
                    >
                      Containers
                      {renderSortIcon('deployments_count')}
                    </button>
                  </th>
                  <th className="py-3 pr-4 font-medium">
                    <button
                      type="button"
                      onClick={() => handleSort('created_at')}
                      className="inline-flex items-center gap-1.5 hover:text-foreground cursor-pointer"
                    >
                      Joined
                      {renderSortIcon('created_at')}
                    </button>
                  </th>
                  <th className="py-3 pl-4 pr-6 text-right font-medium">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {paginatedUsers.map((u) => {
                  const isSelf = u.id === currentUserId;
                  const isBusy = busyId === u.id;
                  return (
                    <tr key={u.id} className="transition-colors hover:bg-muted/30">
                      <td className="py-3.5 pl-6 pr-4">
                        <div className="font-medium text-foreground">
                          {u.name}{' '}
                          {isSelf && (
                            <span className="text-[11px] font-normal text-muted-foreground">
                              (you)
                            </span>
                          )}
                        </div>
                        <div className="text-muted-foreground">{u.email}</div>
                      </td>
                      <td className="py-3.5 pr-4">
                        <Badge variant={u.is_active ? 'success' : 'secondary'}>
                          {u.is_active ? 'Active' : 'Inactive'}
                        </Badge>
                      </td>
                      <td className="whitespace-nowrap py-3.5 pr-4 font-medium text-foreground">
                        {idrFormatter.format(u.balance_idr)}
                      </td>
                      <td className="py-3.5 pr-4 text-muted-foreground">{u.deployments_count}</td>
                      <td className="whitespace-nowrap py-3.5 pr-4 text-muted-foreground">
                        {formatDate(u.created_at)}
                      </td>
                      <td className="py-3.5 pl-4 pr-6 text-right">
                        <div className="inline-flex items-center gap-2">
                          <Button
                            variant="outline"
                            size="sm"
                            disabled={isSelf || isBusy}
                            onClick={() => void handleToggleStatus(u)}
                            title={
                              isSelf
                                ? 'Cannot deactivate your own account'
                                : u.is_active
                                  ? 'Deactivate user'
                                  : 'Activate user'
                            }
                          >
                            {u.is_active ? (
                              <>
                                <UserX className="h-3.5 w-3.5" />
                                Deactivate
                              </>
                            ) : (
                              <>
                                <UserCheck className="h-3.5 w-3.5" />
                                Activate
                              </>
                            )}
                          </Button>
                          <Button
                            variant="destructive"
                            size="sm"
                            disabled={isSelf || isBusy}
                            onClick={() => void handleDelete(u)}
                            title={isSelf ? 'Cannot delete your own account' : 'Delete user'}
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                            Delete
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        {/* Pagination Footer (no top divider line, rows per page + icon-only arrows + numbered boxes) */}
        {!loading && filteredUsers.length > 0 && (
          <div className="flex flex-wrap items-center justify-between gap-4 px-6 py-4 text-xs text-muted-foreground">
            <div className="flex flex-wrap items-center gap-4">
              <div className="flex items-center gap-2">
                <span>Rows per page</span>
                <Select
                  ariaLabel="Rows per page"
                  value={String(pageSize)}
                  options={PAGE_SIZE_OPTIONS}
                  onChange={(v) => setPageSize(Number(v))}
                  placement="top"
                  className="w-[72px]"
                />
              </div>
              <span>
                Showing <strong className="font-medium text-foreground">{startIdx}</strong>–
                <strong className="font-medium text-foreground">{endIdx}</strong> of{' '}
                <strong className="font-medium text-foreground">{filteredUsers.length}</strong>{' '}
                users
              </span>
            </div>

            <div className="flex items-center gap-1.5">
              <Button
                variant="outline"
                size="icon"
                className="h-8 w-8"
                disabled={currentPage <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                aria-label="Previous page"
              >
                <ChevronLeft className="h-4 w-4" />
              </Button>

              {pageNumbers.map((item, idx) =>
                item === 'ellipsis' ? (
                  <span
                    key={`ellipsis-${idx}`}
                    className="flex h-8 w-8 items-center justify-center text-muted-foreground"
                  >
                    …
                  </span>
                ) : (
                  <button
                    key={item}
                    type="button"
                    onClick={() => setPage(item)}
                    className={cn(
                      'flex h-8 w-8 items-center justify-center rounded-md border text-xs font-medium transition-colors cursor-pointer',
                      item === currentPage
                        ? 'border-primary bg-primary text-primary-foreground'
                        : 'border-border bg-card text-foreground hover:bg-secondary',
                    )}
                  >
                    {item}
                  </button>
                ),
              )}

              <Button
                variant="outline"
                size="icon"
                className="h-8 w-8"
                disabled={currentPage >= totalPages}
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                aria-label="Next page"
              >
                <ChevronRight className="h-4 w-4" />
              </Button>
            </div>
          </div>
        )}
      </Card>
    </div>
  );
}
