import { useEffect, type ReactNode } from "react";
import type { Session } from "@supabase/supabase-js";
import { supabase } from "../lib/supabase";
import { useAuth } from "../store/auth";

function syncSession(session: Session | null) {
  if (session) {
    useAuth.getState().setExternalToken(session.access_token, session.user.email);
  } else if (useAuth.getState().source === "supabase") {
    useAuth.getState().logout();
  }
}

export function SupabaseSessionBridge({ children }: { children: ReactNode }) {
  useEffect(() => {
    if (!supabase) return;

    void supabase.auth.getSession().then(({ data }) => syncSession(data.session));
    const { data } = supabase.auth.onAuthStateChange((_event, session) => syncSession(session));

    return () => data.subscription.unsubscribe();
  }, []);

  return children;
}
