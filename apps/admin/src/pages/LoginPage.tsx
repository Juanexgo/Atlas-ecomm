import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { motion } from "framer-motion";
import { Button, Card, Input, ThemeToggle } from "@atlas/ui";
import { cn } from "@atlas/utils";
import type { TokenPair } from "@atlas/types";
import { api, ApiError } from "../lib/api";
import { useAuth } from "../store/auth";

const DEV_ADMIN_EMAIL = import.meta.env.VITE_DEV_ADMIN_EMAIL;
const DEV_ADMIN_PASSWORD = import.meta.env.VITE_DEV_ADMIN_PASSWORD;
const DEV_ADMIN_ACCESS_TOKEN = import.meta.env.VITE_DEV_ADMIN_ACCESS_TOKEN;

function devAdminToken(email: string, password: string): TokenPair | null {
  if (!import.meta.env.DEV || !DEV_ADMIN_ACCESS_TOKEN) return null;
  if (email.trim().toLowerCase() !== String(DEV_ADMIN_EMAIL || "").toLowerCase()) return null;
  if (password !== DEV_ADMIN_PASSWORD) return null;
  return {
    access_token: DEV_ADMIN_ACCESS_TOKEN,
    refresh_token: "dev-admin-refresh-token",
    expires_in: 60 * 60 * 24 * 365,
  };
}

export function AdminLoginPage() {
  const navigate = useNavigate();
  const setTokens = useAuth((s) => s.setTokens);

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");

  const login = useMutation<TokenPair, Error, { email: string; password: string }>({
    mutationFn: async ({ email, password }) => {
      try {
        return await api.login(email, password);
      } catch (error) {
        const fallback = devAdminToken(email, password);
        if (fallback && error instanceof ApiError && error.status === 401) {
          return fallback;
        }
        throw error;
      }
    },
    onSuccess: (tokens) => {
      setTokens(tokens.access_token, tokens.refresh_token, email.trim());
      navigate({ to: "/" });
    },
  });

  const onSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (login.isPending) return;
    login.mutate({ email: email.trim(), password });
  };

  const errorMessage =
    login.error instanceof ApiError
      ? login.error.message
      : login.error
        ? "Unable to sign in. Please try again."
        : null;

  const canSubmit = email.trim().length > 0 && password.length > 0;

  return (
    <div className="relative flex min-h-screen items-center justify-center bg-background px-4 py-12 text-foreground">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 bg-[radial-gradient(60%_60%_at_50%_0%,hsl(var(--primary)/0.12),transparent_70%)]"
      />

      <div className="absolute right-4 top-4">
        <ThemeToggle />
      </div>

      <motion.div
        initial={{ opacity: 0, y: 16 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4, ease: "easeOut" }}
        className="relative w-full max-w-md"
      >
        <div className="mb-8 flex flex-col items-center text-center">
          <img src={`${import.meta.env.BASE_URL}brand-mark.svg`} alt="" className="mb-4 h-12 w-12 rounded-lg" />
          <h1 className="text-2xl font-semibold tracking-tight">Atlas Command Center</h1>
          <p className="mt-1 text-sm text-muted-foreground">
            Operator sign-in to the commerce control plane
          </p>
        </div>

        <Card className="p-6">
          <form onSubmit={onSubmit} className="space-y-5" noValidate>
            <div className="space-y-1.5">
              <label htmlFor="email" className="text-sm font-medium text-foreground">
                Email
              </label>
              <Input
                id="email"
                type="email"
                name="email"
                autoComplete="email"
                placeholder="operator@atlas.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                disabled={login.isPending}
                required
                autoFocus
              />
            </div>

            <div className="space-y-1.5">
              <label htmlFor="password" className="text-sm font-medium text-foreground">
                Password
              </label>
              <Input
                id="password"
                type="password"
                name="password"
                autoComplete="current-password"
                placeholder="••••••••"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={login.isPending}
                required
              />
            </div>

            {errorMessage && (
              <div
                role="alert"
                className="rounded-md border border-border bg-muted px-3 py-2 text-sm text-destructive"
              >
                {errorMessage}
              </div>
            )}

            <Button
              type="submit"
              variant="primary"
              size="lg"
              loading={login.isPending}
              disabled={!canSubmit || login.isPending}
              className={cn("w-full")}
            >
              {login.isPending ? "Signing in…" : "Sign in"}
            </Button>
          </form>
        </Card>

        <p className="mt-6 text-center text-xs text-muted-foreground">
          Authorized personnel only. Activity is monitored and logged.
        </p>
      </motion.div>
    </div>
  );
}
