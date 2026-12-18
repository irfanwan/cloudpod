import { useCallback, useEffect, useState } from 'react';
import {
  fetchAIUsages,
  fetchDeployments,
  fetchWallet,
  fetchWalletTransactions,
  type WalletTransaction,
} from './api/client';
import { AIChatPanel } from './components/AIChatPanel';
import { AIMarketplacePanel } from './components/AIMarketplacePanel';
import { AdminOverviewPanel } from './components/AdminOverviewPanel';
import { AdminUsersPanel } from './components/AdminUsersPanel';
import { AuthForm } from './components/AuthForm';
import { DashboardLayout, type NavSection } from './components/DashboardLayout';
import { DeploymentsPanel } from './components/DeploymentsPanel';
import { OverviewPanel } from './components/OverviewPanel';
import { SettingsPanel } from './components/SettingsPanel';
import { WalletPanel } from './components/WalletPanel';
import { AuthProvider, useAuth } from './context/AuthContext';
import { ThemeProvider } from './context/ThemeContext';

const PATH_TO_SECTION: Record<string, NavSection> = {
  '/': 'overview',
  '/billing': 'wallet',
  '/deployments': 'deployments',
  '/chat': 'chat',
  '/ai': 'ai',
  '/users': 'users',
  '/settings': 'settings',
};

const SECTION_TO_PATH: Record<NavSection, string> = {
  overview: '/',
  wallet: '/billing',
  deployments: '/deployments',
  chat: '/chat',
  ai: '/ai',
  users: '/users',
  settings: '/settings',
};

function getSectionFromPathname(): NavSection {
  const path = window.location.pathname.replace(/\/+$/, '') || '/';
  return PATH_TO_SECTION[path] ?? 'overview';
}

function AppShell() {
  const { user, loading: authLoading, logout } = useAuth();
  const [authMode, setAuthMode] = useState<'login' | 'register'>('login');
  const [activeSection, setActiveSectionState] = useState<NavSection>(getSectionFromPathname);

  const setActiveSection = useCallback((section: NavSection) => {
    setActiveSectionState(section);
    const targetPath = SECTION_TO_PATH[section] ?? '/';
    if (window.location.pathname !== targetPath) {
      window.history.pushState({}, '', targetPath);
    }
  }, []);

  useEffect(() => {
    const handlePopState = () => {
      setActiveSectionState(getSectionFromPathname());
    };
    window.addEventListener('popstate', handlePopState);
    return () => window.removeEventListener('popstate', handlePopState);
  }, []);

  const [balanceIDR, setBalanceIDR] = useState<number | null>(null);
  const [runningContainers, setRunningContainers] = useState<number>(0);
  const [totalAIUsages, setTotalAIUsages] = useState<number>(0);
  const [recentTransactions, setRecentTransactions] = useState<WalletTransaction[]>([]);

  const isAdmin = user?.role === 'admin';

  // Reset active section to overview if role changes or an invalid section is selected.
  useEffect(() => {
    if (authLoading) return;
    if (!user) {
      setActiveSectionState('overview');
      return;
    }
    if (isAdmin && !['overview', 'users', 'settings'].includes(activeSection)) {
      setActiveSection('overview');
    } else if (!isAdmin && activeSection === 'users') {
      setActiveSection('overview');
    }
  }, [authLoading, user, isAdmin, activeSection, setActiveSection]);

  const loadUserOverviewData = useCallback(async () => {
    if (!user || user.role === 'admin') {
      setBalanceIDR(null);
      setRunningContainers(0);
      setTotalAIUsages(0);
      setRecentTransactions([]);
      return;
    }
    try {
      const [w, txs, deps, usages] = await Promise.all([
        fetchWallet(),
        fetchWalletTransactions(5, 0),
        fetchDeployments(),
        fetchAIUsages(),
      ]);
      setBalanceIDR(w.balance_idr);
      setRecentTransactions(txs);
      setRunningContainers(deps.filter((d) => d.status === 'running').length);
      setTotalAIUsages(usages.length);
    } catch {
      // Panels handle their own error states when active.
    }
  }, [user]);

  useEffect(() => {
    void loadUserOverviewData();
  }, [loadUserOverviewData, activeSection]);

  if (authLoading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background text-sm text-muted-foreground">
        Loading CloudPod...
      </div>
    );
  }

  if (!user) {
    return (
      <AuthForm
        mode={authMode}
        onSwitchMode={() => setAuthMode((prev) => (prev === 'login' ? 'register' : 'login'))}
      />
    );
  }

  return (
    <DashboardLayout
      user={user}
      activeSection={activeSection}
      onSelectSection={setActiveSection}
      onLogout={logout}
    >
      {isAdmin ? (
        <>
          {activeSection === 'overview' && (
            <AdminOverviewPanel onManageUsers={() => setActiveSection('users')} />
          )}
          {activeSection === 'users' && <AdminUsersPanel currentUserId={user.id} />}
          {activeSection === 'settings' && <SettingsPanel user={user} />}
        </>
      ) : (
        <>
          {activeSection === 'overview' && (
            <OverviewPanel
              balanceIDR={balanceIDR ?? 0}
              runningContainers={runningContainers}
              totalAIUsages={totalAIUsages}
              recentTransactions={recentTransactions}
              onNavigate={setActiveSection}
            />
          )}
          {activeSection === 'wallet' && (
            <WalletPanel onBalanceUpdated={(bal) => setBalanceIDR(bal)} />
          )}
          {activeSection === 'deployments' && <DeploymentsPanel />}
          {activeSection === 'chat' && (
            <AIChatPanel onBalanceUpdated={() => void loadUserOverviewData()} />
          )}
          {activeSection === 'ai' && (
            <AIMarketplacePanel onUsageCompleted={() => void loadUserOverviewData()} />
          )}
          {activeSection === 'settings' && <SettingsPanel user={user} />}
        </>
      )}
    </DashboardLayout>
  );
}

export default function App() {
  return (
    <ThemeProvider>
      <AuthProvider>
        <AppShell />
      </AuthProvider>
    </ThemeProvider>
  );
}
