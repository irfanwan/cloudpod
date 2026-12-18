import { useState, type ReactNode } from 'react';
import {
  Box,
  Cloud,
  LayoutDashboard,
  Menu,
  MessageSquare,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Settings,
  Sparkles,
  Sun,
  Users,
  Wallet,
  X,
} from 'lucide-react';
import { type User } from '../api/client';
import { useTheme } from '../context/ThemeContext';
import { cn } from '../lib/utils';
import { AdminNotificationBell } from './AdminNotificationBell';
import { ProfileDropdown } from './ProfileDropdown';
import { Badge } from './ui/badge';
import { Button } from './ui/button';

export type NavSection =
  | 'overview'
  | 'wallet'
  | 'deployments'
  | 'chat'
  | 'ai'
  | 'users'
  | 'settings';

interface DashboardLayoutProps {
  user: User;
  activeSection: NavSection;
  onSelectSection: (section: NavSection) => void;
  onLogout: () => Promise<void>;
  children: ReactNode;
}

const USER_NAV_ITEMS: { id: NavSection; label: string; icon: typeof LayoutDashboard }[] = [
  { id: 'overview', label: 'Dashboard', icon: LayoutDashboard },
  { id: 'wallet', label: 'Billing', icon: Wallet },
  { id: 'deployments', label: 'Deployments', icon: Box },
  { id: 'chat', label: 'Chat', icon: MessageSquare },
  { id: 'ai', label: 'AI', icon: Sparkles },
  { id: 'settings', label: 'Settings', icon: Settings },
];

const ADMIN_NAV_ITEMS: { id: NavSection; label: string; icon: typeof LayoutDashboard }[] = [
  { id: 'overview', label: 'Dashboard', icon: LayoutDashboard },
  { id: 'users', label: 'Users', icon: Users },
  { id: 'settings', label: 'Settings', icon: Settings },
];

export function DashboardLayout({
  user,
  activeSection,
  onSelectSection,
  onLogout,
  children,
}: DashboardLayoutProps) {
  const { theme, toggleTheme } = useTheme();
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);

  const isAdmin = user.role === 'admin';
  const navItems = isAdmin ? ADMIN_NAV_ITEMS : USER_NAV_ITEMS;

  function handleNavSelect(section: NavSection) {
    onSelectSection(section);
    setMobileOpen(false);
  }

  const isChat = activeSection === 'chat';

  return (
    <div
      className={cn(
        'flex bg-background text-foreground',
        isChat ? 'h-screen overflow-hidden' : 'min-h-screen',
      )}
    >
      {/* Mobile backdrop */}
      {mobileOpen && (
        <div
          className="fixed inset-0 z-40 bg-black/50 backdrop-blur-xs lg:hidden"
          onClick={() => setMobileOpen(false)}
        />
      )}

      {/* Sidebar */}
      <aside
        className={cn(
          'fixed inset-y-0 left-0 z-50 flex flex-col border-r border-border bg-card transition-all duration-200 lg:sticky lg:top-0 lg:h-screen',
          sidebarCollapsed ? 'lg:w-[72px]' : 'lg:w-64',
          mobileOpen ? 'w-64 translate-x-0' : '-translate-x-full lg:translate-x-0',
        )}
      >
        <div
          className={cn(
            'flex h-16 items-center border-b border-border px-4',
            sidebarCollapsed ? 'lg:justify-center' : 'justify-between',
          )}
        >
          <button
            type="button"
            onClick={() => handleNavSelect('overview')}
            className="flex items-center gap-2.5 overflow-hidden cursor-pointer"
          >
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary text-primary-foreground">
              <Cloud className="h-4 w-4" />
            </div>
            {!sidebarCollapsed && (
              <div className="flex items-center gap-2 overflow-hidden">
                <span className="truncate text-base font-semibold tracking-tight text-foreground">
                  CloudPod
                </span>
                {isAdmin && (
                  <Badge variant="outline" className="px-1.5 py-0 text-[10px] uppercase">
                    Admin
                  </Badge>
                )}
              </div>
            )}
          </button>

          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={() => setMobileOpen(false)}
            className="lg:hidden"
            aria-label="Close sidebar"
          >
            <X className="h-4 w-4" />
          </Button>
        </div>

        <nav className="flex-1 space-y-1 p-3">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = activeSection === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => handleNavSelect(item.id)}
                title={sidebarCollapsed ? item.label : undefined}
                className={cn(
                  'flex w-full items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors cursor-pointer',
                  sidebarCollapsed && 'lg:justify-center lg:px-0',
                  active
                    ? 'bg-accent text-accent-foreground font-semibold'
                    : 'text-muted-foreground hover:bg-secondary hover:text-foreground',
                )}
              >
                <Icon className="h-4 w-4 shrink-0" />
                {!sidebarCollapsed && <span className="truncate">{item.label}</span>}
              </button>
            );
          })}
        </nav>
      </aside>

      {/* Main Content */}
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-16 items-center justify-between gap-4 border-b border-border bg-card/85 px-4 backdrop-blur sm:px-6">
          <div className="flex items-center gap-3">
            {/* Mobile menu button */}
            <Button
              type="button"
              variant="ghost"
              size="icon"
              onClick={() => setMobileOpen(true)}
              className="lg:hidden"
              aria-label="Open menu"
            >
              <Menu className="h-4 w-4" />
            </Button>

            {/* Desktop collapse/expand button */}
            <Button
              type="button"
              variant="ghost"
              size="icon"
              onClick={() => setSidebarCollapsed((prev) => !prev)}
              className="hidden lg:inline-flex"
              aria-label={sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'}
              title={sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'}
            >
              {sidebarCollapsed ? (
                <PanelLeftOpen className="h-4 w-4" />
              ) : (
                <PanelLeftClose className="h-4 w-4" />
              )}
            </Button>
          </div>

          <div className="flex items-center gap-2 sm:gap-3">
            {isAdmin && (
              <AdminNotificationBell onOpenUsers={() => onSelectSection('users')} />
            )}

            <Button
              type="button"
              variant="ghost"
              size="icon"
              onClick={toggleTheme}
              aria-label="Toggle theme"
              title={theme === 'light' ? 'Switch to dark mode' : 'Switch to light mode'}
            >
              {theme === 'light' ? <Moon className="h-4 w-4" /> : <Sun className="h-4 w-4" />}
            </Button>

            <ProfileDropdown
              user={user}
              onOpenSettings={() => onSelectSection('settings')}
              onLogout={onLogout}
            />
          </div>
        </header>

        <main
          className={cn(
            'w-full flex-1',
            isChat
              ? 'min-h-0 overflow-hidden p-0'
              : 'mx-auto max-w-6xl p-4 sm:p-6',
          )}
        >
          {children}
        </main>
      </div>
    </div>
  );
}
