import { useEffect, useRef, useState } from 'react';
import { ChevronDown, LogOut, Settings } from 'lucide-react';
import { type User } from '../api/client';

interface ProfileDropdownProps {
  user: User;
  onOpenSettings: () => void;
  onLogout: () => Promise<void>;
}

function DefaultAvatar() {
  return (
    <svg
      viewBox="0 0 64 64"
      className="h-8 w-8 shrink-0 rounded-full"
      aria-hidden="true"
    >
      <circle cx="32" cy="32" r="32" className="fill-slate-300 dark:fill-zinc-700" />
      <circle cx="32" cy="24" r="11" className="fill-slate-100 dark:fill-zinc-400" />
      <path
        d="M12 56c3.8-10.2 11.4-16 20-16s16.2 5.8 20 16a31.8 31.8 0 0 1-40 0Z"
        className="fill-slate-100 dark:fill-zinc-400"
      />
    </svg>
  );
}

export function ProfileDropdown({
  user,
  onOpenSettings,
  onLogout,
}: ProfileDropdownProps) {
  const [open, setOpen] = useState(false);
  const [loggingOut, setLoggingOut] = useState(false);
  const menuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        setOpen(false);
      }
    }

    document.addEventListener('mousedown', handleClickOutside);
    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('mousedown', handleClickOutside);
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, []);

  async function handleLogoutClick() {
    setLoggingOut(true);
    try {
      await onLogout();
    } finally {
      setLoggingOut(false);
      setOpen(false);
    }
  }

  return (
    <div ref={menuRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen((prev) => !prev)}
        aria-expanded={open}
        aria-haspopup="menu"
        className="flex items-center gap-2 rounded-full p-1 pr-2 text-sm transition-colors hover:bg-secondary cursor-pointer"
      >
        <DefaultAvatar />
        <span className="hidden max-w-[120px] truncate text-xs font-medium text-foreground sm:inline">
          {user.name}
        </span>
        <ChevronDown className="h-3.5 w-3.5 text-muted-foreground" />
      </button>

      {open && (
        <div
          role="menu"
          className="absolute right-0 mt-2 w-60 origin-top-right rounded-xl border border-border bg-popover p-1.5 text-popover-foreground shadow-lg"
        >
          <div className="px-2.5 py-2">
            <p className="truncate text-sm font-semibold text-foreground">{user.name}</p>
            <p className="truncate text-xs text-muted-foreground">{user.email}</p>
          </div>

          <div className="my-1 h-px bg-border" />

          <button
            type="button"
            role="menuitem"
            onClick={() => {
              setOpen(false);
              onOpenSettings();
            }}
            className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-foreground transition-colors hover:bg-secondary cursor-pointer"
          >
            <Settings className="h-4 w-4 text-muted-foreground" />
            Settings
          </button>

          <button
            type="button"
            role="menuitem"
            disabled={loggingOut}
            onClick={() => void handleLogoutClick()}
            className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-destructive transition-colors hover:bg-destructive/10 disabled:opacity-50 cursor-pointer"
          >
            <LogOut className="h-4 w-4" />
            {loggingOut ? 'Logging out...' : 'Log out'}
          </button>
        </div>
      )}
    </div>
  );
}
