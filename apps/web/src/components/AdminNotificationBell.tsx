import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Bell, UserPlus } from 'lucide-react';
import { fetchAdminUsers, type AdminUserSummary } from '../api/client';
import { Button } from './ui/button';

const SEEN_AT_KEY = 'cloudpod_admin_notif_seen_at';

interface AdminNotificationBellProps {
  onOpenUsers: () => void;
}

function formatRelativeTime(iso: string): string {
  const ts = new Date(iso).getTime();
  if (Number.isNaN(ts)) return '';
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return 'Just now';
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr}h ago`;
  const diffDay = Math.floor(diffHr / 24);
  return `${diffDay}d ago`;
}

export function AdminNotificationBell({ onOpenUsers }: AdminNotificationBellProps) {
  const [open, setOpen] = useState(false);
  const [users, setUsers] = useState<AdminUserSummary[]>([]);
  const [seenAt, setSeenAt] = useState<number>(() => {
    try {
      const saved = Number(localStorage.getItem(SEEN_AT_KEY));
      if (!Number.isNaN(saved) && saved > 0) return saved;
    } catch {
      // ignore
    }
    return Date.now() - 24 * 60 * 60 * 1000;
  });

  const menuRef = useRef<HTMLDivElement | null>(null);

  const loadRecentUsers = useCallback(async () => {
    try {
      const list = await fetchAdminUsers();
      const sorted = [...list]
        .filter((u) => u.role !== 'admin')
        .sort((a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime());
      setUsers(sorted.slice(0, 8));
    } catch {
      // ignore silent poll errors
    }
  }, []);

  useEffect(() => {
    void loadRecentUsers();
    const interval = window.setInterval(() => {
      void loadRecentUsers();
    }, 60 * 1000);
    return () => window.clearInterval(interval);
  }, [loadRecentUsers]);

  useEffect(() => {
    function handleOutside(e: MouseEvent) {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    if (open) {
      document.addEventListener('mousedown', handleOutside);
    }
    return () => document.removeEventListener('mousedown', handleOutside);
  }, [open]);

  const unreadCount = useMemo(
    () => users.filter((u) => new Date(u.created_at).getTime() > seenAt).length,
    [users, seenAt],
  );

  function handleToggle() {
    const nextOpen = !open;
    setOpen(nextOpen);
    if (nextOpen) {
      void loadRecentUsers();
      const now = Date.now();
      setSeenAt(now);
      try {
        localStorage.setItem(SEEN_AT_KEY, String(now));
      } catch {
        // ignore
      }
    }
  }

  return (
    <div ref={menuRef} className="relative">
      <Button
        type="button"
        variant="ghost"
        size="icon"
        onClick={handleToggle}
        aria-label="Notifications"
        title="Notifications"
        className="relative"
      >
        <Bell className="h-4 w-4" />
        {unreadCount > 0 && (
          <span className="absolute top-1.5 right-1.5 flex h-2 w-2">
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-primary opacity-75" />
            <span className="relative inline-flex h-2 w-2 rounded-full bg-primary" />
          </span>
        )}
      </Button>

      {open && (
        <div className="absolute right-0 z-50 mt-2 w-80 overflow-hidden rounded-xl border border-border bg-card shadow-lg">
          <div className="flex items-center justify-between border-b border-border px-4 py-3">
            <span className="text-xs font-semibold text-foreground">Recent Sign-Ups</span>
            <button
              type="button"
              onClick={() => {
                setOpen(false);
                onOpenUsers();
              }}
              className="text-xs font-medium text-primary hover:underline cursor-pointer"
            >
              View all
            </button>
          </div>

          <div className="max-h-72 overflow-y-auto divide-y divide-border">
            {users.length === 0 ? (
              <div className="px-4 py-8 text-center text-xs text-muted-foreground">
                No user registrations yet.
              </div>
            ) : (
              users.map((u) => (
                <button
                  key={u.id}
                  type="button"
                  onClick={() => {
                    setOpen(false);
                    onOpenUsers();
                  }}
                  className="flex w-full items-start gap-3 px-4 py-3 text-left transition-colors hover:bg-muted/40 cursor-pointer"
                >
                  <div className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-accent text-primary">
                    <UserPlus className="h-3.5 w-3.5" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center justify-between gap-2">
                      <span className="truncate text-xs font-medium text-foreground">{u.name}</span>
                      <span className="shrink-0 text-[11px] text-muted-foreground">
                        {formatRelativeTime(u.created_at)}
                      </span>
                    </div>
                    <p className="mt-0.5 truncate text-[11px] text-muted-foreground">{u.email}</p>
                  </div>
                </button>
              ))
            )}
          </div>
        </div>
      )}
    </div>
  );
}
