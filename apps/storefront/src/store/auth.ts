// Auth store (client state only). Holds the token pair + user identity, persists
// to localStorage, and knows how to refresh. Server data never lives here.
import { create } from "zustand";
import { persist } from "zustand/middleware";

const BASE = import.meta.env.VITE_API_BASE_URL ?? "/api/v1";

interface AuthState {
  accessToken: string | null;
  refreshToken: string | null;
  email: string | null;
  source: "atlas" | "supabase" | null;
  isAuthenticated: () => boolean;
  setTokens: (access: string, refresh: string, email?: string) => void;
  setExternalToken: (access: string, email?: string) => void;
  refresh: () => Promise<boolean>;
  logout: () => void;
}

export const useAuth = create<AuthState>()(
  persist(
    (set, get) => ({
      accessToken: null,
      refreshToken: null,
      email: null,
      source: null,
      isAuthenticated: () => !!get().accessToken,
      setTokens: (access, refresh, email) => set({ accessToken: access, refreshToken: refresh, email: email ?? get().email, source: "atlas" }),
      setExternalToken: (access, email) => set({ accessToken: access, refreshToken: null, email: email ?? get().email, source: "supabase" }),
      refresh: async () => {
        const rt = get().refreshToken;
        if (!rt) return false;
        try {
          const res = await fetch(`${BASE}/auth/refresh`, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ refresh_token: rt }),
          });
          if (!res.ok) {
            get().logout();
            return false;
          }
          const data = await res.json();
          set({ accessToken: data.access_token, refreshToken: data.refresh_token });
          return true;
        } catch {
          return false;
        }
      },
      logout: () => set({ accessToken: null, refreshToken: null, email: null, source: null }),
    }),
    { name: "atlas-auth" },
  ),
);
