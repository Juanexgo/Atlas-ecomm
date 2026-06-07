import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { motion } from "framer-motion";
import { Link, useNavigate } from "@tanstack/react-router";
import { Card, Input, Button } from "@atlas/ui";
import { cn } from "@atlas/utils";
import { api, ApiError } from "../lib/api";
import { useAuth } from "../store/auth";
import type { TokenPair } from "@atlas/types";
import { supabase, supabaseEnabled } from "../lib/supabase";

interface FieldErrors {
  fullName?: string;
  email?: string;
  password?: string;
}

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

function validate(fullName: string, email: string, password: string): FieldErrors {
  const errors: FieldErrors = {};
  if (!fullName.trim()) errors.fullName = "Please enter your full name.";
  if (!email.trim()) errors.email = "Email is required.";
  else if (!EMAIL_RE.test(email.trim())) errors.email = "Enter a valid email address.";
  if (!password) errors.password = "Password is required.";
  else if (password.length < 8) errors.password = "Password must be at least 8 characters.";
  return errors;
}

export function RegisterPage() {
  const navigate = useNavigate();
  const setTokens = useAuth((s) => s.setTokens);
  const setExternalToken = useAuth((s) => s.setExternalToken);

  const [fullName, setFullName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [nativeMode, setNativeMode] = useState(!supabaseEnabled);
  const [feedback, setFeedback] = useState<string | null>(null);
  const [touched, setTouched] = useState<Record<keyof FieldErrors, boolean>>({
    fullName: false,
    email: false,
    password: false,
  });

  const errors = validate(fullName, email, password);
  const hasErrors = Object.keys(errors).length > 0;

  const mutation = useMutation<void, Error>({
    mutationFn: async () => {
      if (nativeMode || !supabase) {
        const tokens: TokenPair = await api.register(email.trim(), password, fullName.trim());
        setTokens(tokens.access_token, tokens.refresh_token, email.trim());
        navigate({ to: "/account" });
        return;
      }
      const { data, error } = await supabase.auth.signUp({
        email: email.trim(),
        password,
        options: { data: { full_name: fullName.trim() } },
      });
      if (error) throw error;
      if (data.session) {
        setExternalToken(data.session.access_token, data.user?.email);
        navigate({ to: "/account" });
      } else {
        setFeedback("Check your inbox to confirm your Supabase account, then sign in.");
      }
    },
  });

  const submitError =
    mutation.error instanceof ApiError
      ? mutation.error.message
      : mutation.error
        ? "Something went wrong. Please try again."
        : null;

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setTouched({ fullName: true, email: true, password: true });
    setFeedback(null);
    if (hasErrors) return;
    mutation.mutate();
  };

  const showError = (field: keyof FieldErrors) => touched[field] && errors[field];

  return (
    <div className="flex min-h-[70vh] items-center justify-center">
      <motion.div
        initial={{ opacity: 0, y: 16 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4, ease: "easeOut" }}
        className="w-full max-w-md"
      >
        <Card className="flex flex-col gap-6">
          <div className="space-y-1.5">
            <h1 className="text-2xl font-semibold tracking-tight">Create your account</h1>
            <p className="text-sm text-muted-foreground">
              Join Atlas Commerce to track orders and check out faster.
            </p>
          </div>

          <p className="rounded-full bg-muted px-3 py-1 text-center text-xs font-medium text-muted-foreground">
            {nativeMode ? "Atlas demo registration" : "Secured by Supabase Auth"}
          </p>

          <form onSubmit={handleSubmit} noValidate className="flex flex-col gap-5">
            <div className="flex flex-col gap-1.5">
              <label htmlFor="fullName" className="text-sm font-medium text-foreground">
                Full name
              </label>
              <Input
                id="fullName"
                type="text"
                autoComplete="name"
                placeholder="Ada Lovelace"
                value={fullName}
                onChange={(e) => setFullName(e.target.value)}
                onBlur={() => setTouched((t) => ({ ...t, fullName: true }))}
                aria-invalid={!!showError("fullName")}
                className={cn(showError("fullName") && "border-destructive")}
              />
              {showError("fullName") && (
                <p className="text-sm text-destructive">{errors.fullName}</p>
              )}
            </div>

            <div className="flex flex-col gap-1.5">
              <label htmlFor="email" className="text-sm font-medium text-foreground">
                Email
              </label>
              <Input
                id="email"
                type="email"
                autoComplete="email"
                placeholder="you@example.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                onBlur={() => setTouched((t) => ({ ...t, email: true }))}
                aria-invalid={!!showError("email")}
                className={cn(showError("email") && "border-destructive")}
              />
              {showError("email") && (
                <p className="text-sm text-destructive">{errors.email}</p>
              )}
            </div>

            <div className="flex flex-col gap-1.5">
              <label htmlFor="password" className="text-sm font-medium text-foreground">
                Password
              </label>
              <Input
                id="password"
                type="password"
                autoComplete="new-password"
                placeholder="At least 8 characters"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                onBlur={() => setTouched((t) => ({ ...t, password: true }))}
                aria-invalid={!!showError("password")}
                className={cn(showError("password") && "border-destructive")}
              />
              {showError("password") ? (
                <p className="text-sm text-destructive">{errors.password}</p>
              ) : (
                <p className="text-sm text-muted-foreground">Use 8 or more characters.</p>
              )}
            </div>

            {(submitError || feedback) && (
              <div className="rounded-md border border-border bg-muted px-3 py-2">
                <p className={submitError ? "text-sm text-destructive" : "text-sm text-success"}>
                  {submitError ?? feedback}
                </p>
              </div>
            )}

            <Button
              type="submit"
              size="lg"
              loading={mutation.isPending}
              disabled={mutation.isPending}
            >
              {nativeMode ? "Create demo account" : "Create Supabase account"}
            </Button>
          </form>

          {supabaseEnabled && (
            <Button
              type="button"
              variant="ghost"
              onClick={() => { setNativeMode((current) => !current); setFeedback(null); mutation.reset(); }}
            >
              {nativeMode ? "Use Supabase Auth" : "Use Atlas demo registration"}
            </Button>
          )}

          <p className="text-center text-sm text-muted-foreground">
            Already have an account?{" "}
            <Link to="/login" className="font-medium text-foreground underline-offset-4 hover:underline">
              Sign in
            </Link>
          </p>
        </Card>
      </motion.div>
    </div>
  );
}
