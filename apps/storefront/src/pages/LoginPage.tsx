import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { motion } from "framer-motion";
import { Link, useNavigate } from "@tanstack/react-router";
import { Card, Button, Input } from "@atlas/ui";
import type { TokenPair } from "@atlas/types";
import { api, ApiError } from "../lib/api";
import { useAuth } from "../store/auth";
import { supabase, supabaseEnabled } from "../lib/supabase";

const DEV_CUSTOMER_EMAIL = import.meta.env.VITE_DEV_CUSTOMER_EMAIL;
const DEV_CUSTOMER_PASSWORD = import.meta.env.VITE_DEV_CUSTOMER_PASSWORD;
const DEV_CUSTOMER_ACCESS_TOKEN = import.meta.env.VITE_DEV_CUSTOMER_ACCESS_TOKEN;

interface LoginResult {
  accessToken: string;
  refreshToken?: string;
  source: "atlas" | "supabase";
}

function devCustomerLogin(email: string, password: string): LoginResult | null {
  if (!import.meta.env.DEV || !DEV_CUSTOMER_ACCESS_TOKEN) return null;
  if (email.trim().toLowerCase() !== String(DEV_CUSTOMER_EMAIL || "").toLowerCase()) return null;
  if (password !== DEV_CUSTOMER_PASSWORD) return null;
  return {
    accessToken: DEV_CUSTOMER_ACCESS_TOKEN,
    refreshToken: "dev-customer-refresh-token",
    source: "atlas",
  };
}

export function LoginPage() {
  const navigate = useNavigate();
  const setTokens = useAuth((s) => s.setTokens);
  const setExternalToken = useAuth((s) => s.setExternalToken);

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [nativeMode, setNativeMode] = useState(!supabaseEnabled);

  const login = useMutation<LoginResult, unknown, { email: string; password: string }>({
    mutationFn: async ({ email, password }) => {
      const fallback = () => {
        const demo = devCustomerLogin(email, password);
        if (demo) return demo;
        return null;
      };

      if (nativeMode || !supabase) {
        try {
          const tokens: TokenPair = await api.login(email, password);
          return { accessToken: tokens.access_token, refreshToken: tokens.refresh_token, source: "atlas" };
        } catch (error) {
          const demo = fallback();
          if (demo && error instanceof ApiError && error.status === 401) return demo;
          throw error;
        }
      }
      const { data, error } = await supabase.auth.signInWithPassword({ email, password });
      if (error) {
        const demo = fallback();
        if (demo) return demo;
        throw error;
      }
      if (!data.session) throw new Error("Supabase did not return an active session.");
      return { accessToken: data.session.access_token, source: "supabase" };
    },
    onSuccess: (result, vars) => {
      if (result.source === "supabase") {
        setExternalToken(result.accessToken, vars.email);
      } else {
        setTokens(result.accessToken, result.refreshToken!, vars.email);
      }
      navigate({ to: "/account" });
    },
  });

  const errorMessage =
    login.error instanceof ApiError
      ? login.error.status === 401
        ? "Incorrect email or password."
        : login.error.message
      : login.error instanceof Error
        ? login.error.message
        : login.isError
          ? "Something went wrong. Please try again."
          : null;

  const canSubmit = email.trim().length > 0 && password.length > 0 && !login.isPending;

  function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!canSubmit) return;
    login.mutate({ email: email.trim(), password });
  }

  return (
    <div className="flex min-h-[70vh] flex-col items-center justify-center px-4">
      <motion.div
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.3, ease: "easeOut" }}
        className="w-full max-w-sm"
      >
        <Card className="flex flex-col gap-6">
          <div className="space-y-1.5 text-center">
            <h1 className="text-2xl font-semibold tracking-tight text-foreground">
              Welcome back
            </h1>
            <p className="text-sm text-muted-foreground">
              {nativeMode ? "Use an Atlas demo account." : "Sign in securely with Supabase Auth."}
            </p>
          </div>

          <form onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
            <div className="space-y-1.5">
              <label htmlFor="email" className="text-sm font-medium text-foreground">
                Email
              </label>
              <Input
                id="email"
                type="email"
                autoComplete="email"
                autoFocus
                placeholder="you@example.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                disabled={login.isPending}
                required
              />
            </div>

            <div className="space-y-1.5">
              <label htmlFor="password" className="text-sm font-medium text-foreground">
                Password
              </label>
              <Input
                id="password"
                type="password"
                autoComplete="current-password"
                placeholder="••••••••"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={login.isPending}
                required
              />
            </div>

            {errorMessage && (
              <p
                role="alert"
                className="rounded-md border border-border bg-muted px-3 py-2 text-sm text-destructive"
              >
                {errorMessage}
              </p>
            )}

            <Button type="submit" size="lg" loading={login.isPending} disabled={!canSubmit}>
              {nativeMode ? "Sign in to demo" : "Sign in with Supabase"}
            </Button>
          </form>

          {supabaseEnabled && (
            <Button
              type="button"
              variant="ghost"
              onClick={() => { setNativeMode((current) => !current); login.reset(); }}
            >
              {nativeMode ? "Use Supabase Auth" : "Use Atlas demo login"}
            </Button>
          )}

          <p className="text-center text-sm text-muted-foreground">
            Don&apos;t have an account?{" "}
            <Link to="/register" className="font-medium text-foreground underline underline-offset-4">
              Create one
            </Link>
          </p>
        </Card>
      </motion.div>
    </div>
  );
}
