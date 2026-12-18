import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import {
  ApiError,
  fetchMe,
  loginUser,
  logoutUser,
  registerUser,
  verifyEmailOTP,
  type User,
} from '../api/client';

const IDLE_TIMEOUT_MS = 30 * 60 * 1000; // 30 minutes
const IDLE_CHECK_INTERVAL_MS = 15 * 1000; // check every 15s
const ACTIVITY_THROTTLE_MS = 5 * 1000; // update timestamp at most every 5s
const LAST_ACTIVITY_KEY = 'cloudpod_last_activity_at';

interface AuthContextValue {
  user: User | null;
  loading: boolean;
  idleNotice: string | null;
  clearIdleNotice: () => void;
  login: (email: string, password: string) => Promise<void>;
  register: (name: string, email: string, password: string) => Promise<void>;
  verifyOTP: (email: string, code: string, name?: string) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [idleNotice, setIdleNotice] = useState<string | null>(null);
  const lastActivityRef = useRef<number>(Date.now());
  const loggingOutIdleRef = useRef(false);

  const touchActivity = useCallback(() => {
    const now = Date.now();
    lastActivityRef.current = now;
    try {
      localStorage.setItem(LAST_ACTIVITY_KEY, String(now));
    } catch {
      // ignore storage errors
    }
  }, []);

  const clearIdleNotice = useCallback(() => {
    setIdleNotice(null);
  }, []);

  const refresh = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    try {
      const currentUser = await fetchMe(signal);
      setUser(currentUser);
      touchActivity();
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        return;
      }
      if (!(err instanceof ApiError && err.status === 401)) {
        // Non-401 error (e.g. backend offline) keeps user null without crashing UI.
      }
      setUser(null);
    } finally {
      setLoading(false);
    }
  }, [touchActivity]);

  useEffect(() => {
    const controller = new AbortController();
    void refresh(controller.signal);
    return () => controller.abort();
  }, [refresh]);

  const login = useCallback(
    async (email: string, password: string) => {
      const loggedInUser = await loginUser({ email, password });
      setIdleNotice(null);
      touchActivity();
      setUser(loggedInUser);
    },
    [touchActivity],
  );

  const register = useCallback(
    async (name: string, email: string, password: string) => {
      const createdUser = await registerUser({ name, email, password });
      setIdleNotice(null);
      touchActivity();
      setUser(createdUser);
    },
    [touchActivity],
  );

  const verifyOTP = useCallback(
    async (email: string, code: string, name?: string) => {
      const authedUser = await verifyEmailOTP({ email, code, name });
      setIdleNotice(null);
      touchActivity();
      setUser(authedUser);
    },
    [touchActivity],
  );

  const logout = useCallback(async () => {
    try {
      await logoutUser();
    } finally {
      try {
        localStorage.removeItem(LAST_ACTIVITY_KEY);
      } catch {
        // ignore
      }
      setUser(null);
    }
  }, []);

  // Automatic idle session timeout (30 minutes of inactivity -> revoke session & log out).
  useEffect(() => {
    if (!user) {
      loggingOutIdleRef.current = false;
      return;
    }

    touchActivity();

    const handleActivity = () => {
      const now = Date.now();
      if (now - lastActivityRef.current >= ACTIVITY_THROTTLE_MS) {
        touchActivity();
      }
    };

    const checkIdle = () => {
      if (loggingOutIdleRef.current) return;
      let lastActive = lastActivityRef.current;
      try {
        const stored = Number(localStorage.getItem(LAST_ACTIVITY_KEY));
        if (!Number.isNaN(stored) && stored > lastActive) {
          lastActive = stored;
          lastActivityRef.current = stored;
        }
      } catch {
        // ignore
      }

      if (Date.now() - lastActive >= IDLE_TIMEOUT_MS) {
        loggingOutIdleRef.current = true;
        setIdleNotice('Your session expired due to inactivity. Please log in again.');
        void logout();
      }
    };

    const handleVisibility = () => {
      if (document.visibilityState === 'visible') {
        checkIdle();
      }
    };

    const events: (keyof WindowEventMap)[] = [
      'mousemove',
      'mousedown',
      'keydown',
      'scroll',
      'touchstart',
      'click',
    ];
    for (const evt of events) {
      window.addEventListener(evt, handleActivity, { passive: true });
    }
    document.addEventListener('visibilitychange', handleVisibility);
    const intervalId = window.setInterval(checkIdle, IDLE_CHECK_INTERVAL_MS);

    return () => {
      for (const evt of events) {
        window.removeEventListener(evt, handleActivity);
      }
      document.removeEventListener('visibilitychange', handleVisibility);
      window.clearInterval(intervalId);
    };
  }, [user, logout, touchActivity]);

  return (
    <AuthContext.Provider
      value={{
        user,
        loading,
        idleNotice,
        clearIdleNotice,
        login,
        register,
        verifyOTP,
        logout,
        refresh: () => refresh(),
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used inside AuthProvider');
  }
  return ctx;
}
