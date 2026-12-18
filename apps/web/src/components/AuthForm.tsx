import { useEffect, useState, type FormEvent } from 'react';
import { ArrowLeft, Cloud } from 'lucide-react';
import {
  ApiError,
  fetchAuthProviders,
  getGoogleLoginURL,
  requestEmailOTP,
  type AuthProviders,
} from '../api/client';
import { useAuth } from '../context/AuthContext';
import { TurnstileWidget } from './TurnstileWidget';
import { Alert } from './ui/alert';
import { Button } from './ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from './ui/card';
import { Input } from './ui/input';

interface AuthFormProps {
  mode: 'login' | 'register';
  onSwitchMode: () => void;
}

function GoogleIcon() {
  return (
    <svg className="h-4 w-4" viewBox="0 0 24 24" aria-hidden="true">
      <path
        fill="#4285F4"
        d="M23.745 12.27c0-.79-.07-1.54-.19-2.27h-11.3v4.51h6.47c-.29 1.48-1.14 2.73-2.4 3.58v3h3.86c2.26-2.09 3.56-5.17 3.56-8.82Z"
      />
      <path
        fill="#34A853"
        d="M12.255 24c3.24 0 5.95-1.08 7.93-2.91l-3.86-3c-1.08.72-2.45 1.16-4.07 1.16-3.13 0-5.78-2.11-6.73-4.96h-3.98v3.09C3.515 21.3 7.565 24 12.255 24Z"
      />
      <path
        fill="#FBBC05"
        d="M5.525 14.29c-.25-.72-.38-1.49-.38-2.29s.14-1.57.38-2.29V6.62h-3.98a11.86 11.86 0 0 0 0 10.76l3.98-3.09Z"
      />
      <path
        fill="#EA4335"
        d="M12.255 4.75c1.77 0 3.35.61 4.6 1.8l3.42-3.42C18.205 1.19 15.495 0 12.255 0c-4.69 0-8.74 2.7-10.71 6.62l3.98 3.09c.95-2.85 3.6-4.96 6.73-4.96Z"
      />
    </svg>
  );
}

export function AuthForm({ mode, onSwitchMode }: AuthFormProps) {
  const { verifyOTP, idleNotice, clearIdleNotice } = useAuth();
  const [providers, setProviders] = useState<AuthProviders | null>(null);

  const [step, setStep] = useState<'email' | 'code'>('email');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [code, setCode] = useState('');
  const [deliveryMode, setDeliveryMode] = useState<string>('email');

  const [error, setError] = useState<string | null>(() => {
    const params = new URLSearchParams(window.location.search);
    const authErr = params.get('auth_error');
    if (authErr === 'google_state_invalid') {
      return 'Google Sign-In session expired. Please try again.';
    }
    if (authErr === 'google_login_failed') {
      return 'Google Sign-In failed. Please try again or use Email verification.';
    }
    return null;
  });
  const [info, setInfo] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [turnstileToken, setTurnstileToken] = useState<string | null>(null);
  const [turnstileResetKey, setTurnstileResetKey] = useState(0);
  const [resendCooldown, setResendCooldown] = useState(0);

  const isRegister = mode === 'register';
  const turnstileSiteKey = providers?.turnstile_site_key || '';
  const turnstileEnabled = Boolean(turnstileSiteKey);

  useEffect(() => {
    if (resendCooldown <= 0) return;
    const timer = window.setInterval(() => {
      setResendCooldown((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [resendCooldown]);

  useEffect(() => {
    const controller = new AbortController();
    fetchAuthProviders(controller.signal)
      .then((res) => setProviders(res))
      .catch(() => setProviders({ otp: true, otp_delivery: 'dev_log', google: false }));
    return () => controller.abort();
  }, []);

  function handleSwitchMode() {
    clearIdleNotice();
    setError(null);
    setInfo(null);
    setStep('email');
    setCode('');
    setResendCooldown(0);
    setTurnstileToken(null);
    setTurnstileResetKey((k) => k + 1);
    onSwitchMode();
  }

  async function handleRequestCode(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setInfo(null);

    const trimmedEmail = email.trim();
    if (!trimmedEmail) {
      setError('Email address is required.');
      return;
    }
    if (isRegister && name.trim().length > 0 && name.trim().length < 2) {
      setError('Full name must be at least 2 characters.');
      return;
    }
    if (turnstileEnabled && !turnstileToken) {
      setError('Please complete the security verification first.');
      return;
    }

    setSubmitting(true);
    try {
      const res = await requestEmailOTP(trimmedEmail, turnstileToken ?? undefined);
      setDeliveryMode(res.delivery);
      setStep('code');
      setCode('');
      setResendCooldown(60);
      setTurnstileToken(null);
      if (res.delivery === 'dev_log') {
        setInfo(
          'Development mode: check the backend server log for your 6-digit verification code (configure SMTP in .env to send real emails).',
        );
      } else {
        setInfo(`We sent a 6-digit verification code to ${trimmedEmail}.`);
      }
    } catch (err) {
      setTurnstileToken(null);
      setTurnstileResetKey((k) => k + 1);
      if (err instanceof ApiError) {
        setError(err.message);
      } else if (err instanceof Error) {
        setError(`Unable to connect to the server: ${err.message}`);
      } else {
        setError('Failed to send verification code.');
      }
    } finally {
      setSubmitting(false);
    }
  }

  async function handleVerifyCode(e: FormEvent) {
    e.preventDefault();
    setError(null);

    const cleanCode = code.replace(/\D/g, '').slice(0, 6);
    if (cleanCode.length !== 6) {
      setError('Please enter the 6-digit verification code.');
      return;
    }

    setSubmitting(true);
    try {
      await verifyOTP(email.trim(), cleanCode, isRegister ? name.trim() : undefined);
      if (window.location.search.includes('auth_error=')) {
        window.history.replaceState({}, '', window.location.pathname);
      }
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else if (err instanceof Error) {
        setError(err.message);
      } else {
        setError('Verification failed. Please try again.');
      }
    } finally {
      setSubmitting(false);
    }
  }

  async function handleResend() {
    if (resendCooldown > 0) return;
    if (turnstileEnabled) {
      setStep('email');
      setError(null);
      setInfo('Please complete security verification to request a new code.');
      setResendCooldown(0);
      setTurnstileToken(null);
      setTurnstileResetKey((k) => k + 1);
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      const res = await requestEmailOTP(email.trim());
      setDeliveryMode(res.delivery);
      setResendCooldown(60);
      setInfo(
        res.delivery === 'dev_log'
          ? 'A new 6-digit code was written to the backend server log.'
          : `A new 6-digit verification code was sent to ${email.trim()}.`,
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to resend code.');
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="flex min-h-screen flex-col bg-background text-foreground">
      <header className="flex h-16 items-center justify-between border-b border-border bg-card/85 px-6 backdrop-blur">
        <div className="flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
            <Cloud className="h-4 w-4" />
          </div>
          <span className="text-base font-semibold tracking-tight text-foreground">CloudPod</span>
        </div>

        <Button type="button" variant="outline" size="sm" onClick={handleSwitchMode}>
          {isRegister ? 'Log In' : 'Sign Up'}
        </Button>
      </header>

      <main className="flex flex-1 items-center justify-center p-6">
        <Card className="w-full max-w-md">
          <CardHeader className="space-y-1.5 text-center">
            <CardTitle className="text-2xl font-semibold tracking-tight">
              {step === 'code'
                ? 'Check your email'
                : isRegister
                  ? 'Create your account'
                  : 'Log in to CloudPod'}
            </CardTitle>
            <CardDescription className="text-sm">
              {step === 'code'
                ? `Enter the 6-digit code for ${email.trim()}`
                : isRegister
                  ? 'Start building on CloudPod today.'
                  : 'Access your cloud workspace.'}
            </CardDescription>
          </CardHeader>

          <CardContent className="space-y-4">
            {idleNotice && <Alert variant="info">{idleNotice}</Alert>}
            {step === 'email' ? (
              <>
                {providers?.google && (
                  <>
                    <a
                      href={getGoogleLoginURL()}
                      className="inline-flex h-9 w-full items-center justify-center gap-2 rounded-md border border-border bg-card px-4 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent"
                    >
                      <GoogleIcon />
                      Continue with Google
                    </a>

                    <div className="relative">
                      <div className="absolute inset-0 flex items-center">
                        <span className="w-full border-t border-border" />
                      </div>
                      <div className="relative flex justify-center text-xs uppercase">
                        <span className="bg-card px-2 text-muted-foreground">or</span>
                      </div>
                    </div>
                  </>
                )}

                <form onSubmit={handleRequestCode} className="space-y-4">
                  {isRegister && (
                    <div className="space-y-1.5">
                      <label htmlFor="name" className="text-xs font-medium text-foreground">
                        Full Name
                      </label>
                      <Input
                        id="name"
                        type="text"
                        maxLength={120}
                        value={name}
                        onChange={(e) => setName(e.target.value)}
                        placeholder="John Doe"
                      />
                    </div>
                  )}

                  <div className="space-y-1.5">
                    <label htmlFor="email" className="text-xs font-medium text-foreground">
                      Email Address
                    </label>
                    <Input
                      id="email"
                      type="email"
                      required
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      placeholder="name@example.com"
                    />
                  </div>

                  {turnstileEnabled && (
                    <TurnstileWidget
                      siteKey={turnstileSiteKey}
                      resetKey={turnstileResetKey}
                      onVerify={(token) => setTurnstileToken(token)}
                      onExpire={() => setTurnstileToken(null)}
                    />
                  )}

                  {error && <Alert variant="destructive">{error}</Alert>}

                  <Button
                    type="submit"
                    disabled={submitting || (turnstileEnabled && !turnstileToken)}
                    className="w-full"
                  >
                    {submitting ? 'Sending code...' : 'Continue with Email'}
                  </Button>
                </form>

                {providers && !providers.google && (
                  <p className="text-center text-[11px] text-muted-foreground">
                    Google Sign-In can be enabled by adding{' '}
                    <code className="rounded bg-secondary px-1 py-0.5">GOOGLE_CLIENT_ID</code> in{' '}
                    <code className="rounded bg-secondary px-1 py-0.5">.env</code>.
                  </p>
                )}

                <div className="pt-1 text-center text-xs text-muted-foreground">
                  {isRegister ? 'Already have an account?' : "Don't have an account?"}{' '}
                  <button
                    type="button"
                    onClick={handleSwitchMode}
                    className="font-medium text-primary underline-offset-4 hover:underline cursor-pointer"
                  >
                    {isRegister ? 'Log In' : 'Sign Up'}
                  </button>
                </div>
              </>
            ) : (
              <form onSubmit={handleVerifyCode} className="space-y-4">
                {info && (
                  <Alert variant={deliveryMode === 'dev_log' ? 'info' : 'success'}>{info}</Alert>
                )}

                <div className="space-y-1.5">
                  <label htmlFor="otp-code" className="text-xs font-medium text-foreground">
                    Verification Code
                  </label>
                  <Input
                    id="otp-code"
                    type="text"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    required
                    maxLength={6}
                    value={code}
                    onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
                    placeholder="123456"
                    className="text-center font-mono text-lg tracking-[0.35em]"
                  />
                </div>

                {error && <Alert variant="destructive">{error}</Alert>}

                <Button type="submit" disabled={submitting} className="w-full">
                  {submitting ? 'Verifying...' : 'Verify & Continue'}
                </Button>

                <div className="flex items-center justify-between pt-1 text-xs">
                  <button
                    type="button"
                    onClick={() => {
                      setStep('email');
                      setResendCooldown(0);
                      setError(null);
                      setInfo(null);
                    }}
                    className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground cursor-pointer"
                  >
                    <ArrowLeft className="h-3.5 w-3.5" />
                    Change email
                  </button>
                  <button
                    type="button"
                    disabled={submitting || resendCooldown > 0}
                    onClick={() => void handleResend()}
                    className="font-medium text-primary underline-offset-4 hover:underline disabled:cursor-not-allowed disabled:text-muted-foreground disabled:no-underline cursor-pointer"
                  >
                    {resendCooldown > 0 ? `Resend code (${resendCooldown}s)` : 'Resend code'}
                  </button>
                </div>
              </form>
            )}
          </CardContent>
        </Card>
      </main>
    </div>
  );
}
