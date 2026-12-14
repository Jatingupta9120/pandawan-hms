import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';

import { api, apiConfig } from './api';
import { storage } from './storage';
import type { Role, Staff } from './types';

const TOKEN_KEY = 'pandawan.token';
const URL_KEY = 'pandawan.serverUrl';

type AuthState = {
  ready: boolean;
  staff: Staff | null;
  login(staffId: number, pin: string): Promise<void>;
  logout(): Promise<void>;
  setServerUrl(url: string): Promise<void>;
  /** Owner can do everything; otherwise role must match one of `roles`. */
  can(...roles: Role[]): boolean;
};

const Ctx = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [ready, setReady] = useState(false);
  const [staff, setStaff] = useState<Staff | null>(null);

  const logout = useCallback(async () => {
    apiConfig.setToken(null);
    setStaff(null);
    await storage.remove(TOKEN_KEY);
  }, []);

  useEffect(() => {
    apiConfig.onUnauthorized(() => void logout());
    (async () => {
      const url = await storage.get(URL_KEY);
      if (url) apiConfig.setBaseUrl(url);
      const token = await storage.get(TOKEN_KEY);
      if (token) {
        apiConfig.setToken(token);
        try {
          setStaff(await api.get<Staff>('/api/auth/me'));
        } catch {
          apiConfig.setToken(null);
        }
      }
      setReady(true);
    })();
  }, [logout]);

  const value = useMemo<AuthState>(
    () => ({
      ready,
      staff,
      async login(staffId, pin) {
        const res = await api.post<{ token: string; staff: Staff }>('/api/auth/login', { staffId, pin });
        apiConfig.setToken(res.token);
        await storage.set(TOKEN_KEY, res.token);
        setStaff(res.staff);
      },
      logout,
      async setServerUrl(url) {
        apiConfig.setBaseUrl(url);
        await storage.set(URL_KEY, apiConfig.baseUrl);
      },
      can: (...roles) => !!staff && (staff.role === 'owner' || roles.includes(staff.role)),
    }),
    [ready, staff, logout],
  );

  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthState {
  const v = useContext(Ctx);
  if (!v) throw new Error('useAuth outside AuthProvider');
  return v;
}
