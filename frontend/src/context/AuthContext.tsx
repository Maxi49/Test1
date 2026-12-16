import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import * as authApi from "@/api/auth";
import * as usersApi from "@/api/users";
import {
  ApiError,
  getStoredToken,
  setStoredToken,
  setUnauthorizedHandler,
} from "@/api/client";
import type { UserProfileDTO } from "@/types/api";

interface AuthContextValue {
  user: UserProfileDTO | null;
  token: string | null;
  bootstrapping: boolean;
  login: (payload: authApi.LoginPayload) => Promise<void>;
  register: (payload: authApi.RegisterPayload) => Promise<void>;
  logout: () => void;
  refreshUser: () => Promise<UserProfileDTO | null>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [token, setToken] = useState<string | null>(() => getStoredToken());
  const [user, setUser] = useState<UserProfileDTO | null>(null);
  const [bootstrapping, setBootstrapping] = useState<boolean>(() =>
    Boolean(getStoredToken()),
  );
  // Prevents redundant GET /api/users/me + splash flash right after login/register hydrates user
  const hydratedTokenRef = useRef<string | null>(null);

  const logout = useCallback(() => {
    hydratedTokenRef.current = null;
    setStoredToken(null);
    setToken(null);
    setUser(null);
  }, []);

  useEffect(() => {
    setUnauthorizedHandler(logout);
    return () => setUnauthorizedHandler(null);
  }, [logout]);

  const refreshUser = useCallback(async (): Promise<UserProfileDTO | null> => {
    const currentToken = getStoredToken();
    if (!currentToken) {
      setUser(null);
      return null;
    }
    try {
      const profile = await usersApi.getMe();
      setUser(profile);
      return profile;
    } catch {
      return null;
    }
  }, []);

  useEffect(() => {
    if (!token) {
      setBootstrapping(false);
      return;
    }
    if (hydratedTokenRef.current === token) {
      setBootstrapping(false);
      return;
    }
    let active = true;
    setBootstrapping(true);
    usersApi
      .getMe()
      .then((profile) => {
        if (active) {
          hydratedTokenRef.current = token;
          setUser(profile);
        }
      })
      .catch((err) => {
        if (!active) return;
        if (err instanceof ApiError && (err.status === 401 || err.status === 404)) {
          logout();
        }
      })
      .finally(() => {
        if (active) {
          setBootstrapping(false);
        }
      });

    return () => {
      active = false;
    };
  }, [token, logout]);

  const login = useCallback(async (payload: authApi.LoginPayload) => {
    const res = await authApi.login(payload);
    setStoredToken(res.token);
    const profile = await usersApi.getMe();
    hydratedTokenRef.current = res.token;
    setToken(res.token);
    setUser(profile);
  }, []);

  const register = useCallback(async (payload: authApi.RegisterPayload) => {
    const res = await authApi.register(payload);
    setStoredToken(res.token);
    const profile = await usersApi.getMe();
    hydratedTokenRef.current = res.token;
    setToken(res.token);
    setUser(profile);
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      token,
      bootstrapping,
      login,
      register,
      logout,
      refreshUser,
    }),
    [user, token, bootstrapping, login, register, logout, refreshUser],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth debe usarse dentro de AuthProvider");
  }
  return ctx;
}
