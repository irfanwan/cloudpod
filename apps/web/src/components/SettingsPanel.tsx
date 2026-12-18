import { Moon, Sun } from 'lucide-react';
import { type User } from '../api/client';
import { useTheme } from '../context/ThemeContext';
import { cn } from '../lib/utils';
import { Card, CardContent, CardHeader, CardTitle } from './ui/card';

interface SettingsPanelProps {
  user: User;
}

export function SettingsPanel({ user }: SettingsPanelProps) {
  const { theme, setTheme } = useTheme();

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Settings</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Manage your account details and preferences.
        </p>
      </div>

      <Card>
        <CardHeader className="border-b border-border py-4">
          <CardTitle>Account Profile</CardTitle>
        </CardHeader>
        <CardContent className="p-6">
          <dl className="grid grid-cols-1 gap-4 text-sm sm:grid-cols-2">
            <div>
              <dt className="text-xs text-muted-foreground">Full Name</dt>
              <dd className="mt-1 font-medium text-foreground">{user.name}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Email Address</dt>
              <dd className="mt-1 font-medium text-foreground">{user.email}</dd>
            </div>
          </dl>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="border-b border-border py-4">
          <CardTitle>Appearance</CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 gap-3 p-6 sm:grid-cols-2">
          <button
            type="button"
            onClick={() => setTheme('light')}
            className={cn(
              'flex items-center gap-3 rounded-lg border p-4 text-left transition-colors cursor-pointer',
              theme === 'light'
                ? 'border-primary bg-accent/50 text-accent-foreground'
                : 'border-border bg-card hover:bg-accent/40',
            )}
          >
            <Sun className="h-5 w-5" />
            <div>
              <p className="text-sm font-semibold text-foreground">Light Mode</p>
              <p className="text-xs text-muted-foreground">Clean bright workspace</p>
            </div>
          </button>

          <button
            type="button"
            onClick={() => setTheme('dark')}
            className={cn(
              'flex items-center gap-3 rounded-lg border p-4 text-left transition-colors cursor-pointer',
              theme === 'dark'
                ? 'border-primary bg-accent/50 text-accent-foreground'
                : 'border-border bg-card hover:bg-accent/40',
            )}
          >
            <Moon className="h-5 w-5" />
            <div>
              <p className="text-sm font-semibold text-foreground">Dark Mode</p>
              <p className="text-xs text-muted-foreground">Low-glare dark interface</p>
            </div>
          </button>
        </CardContent>
      </Card>
    </div>
  );
}
