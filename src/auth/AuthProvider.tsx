import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState, type ReactNode } from "react";

import { SESSION_EXPIRED_EVENT, apiFetch } from "@/api/client";
import type { Bootstrap } from "@/api/types";
import { SessionExpiredDialog } from "./SessionExpiredDialog";
import { AuthContext, type AuthContextValue } from "./auth-context";

export function AuthProvider({ children }: { children: ReactNode }) {
  const [sessionExpired, setSessionExpired] = useState(false);
  const query = useQuery<Bootstrap>({
    queryKey: ["bootstrap"],
    queryFn: () => apiFetch<Bootstrap>("/api/bootstrap"),
    retry: false,
    refetchOnWindowFocus: false,
    staleTime: 30_000,
  });

  useEffect(() => {
    const handleExpired = () => setSessionExpired(true);
    window.addEventListener(SESSION_EXPIRED_EVENT, handleExpired);
    return () => window.removeEventListener(SESSION_EXPIRED_EVENT, handleExpired);
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      bootstrap: query.data,
      isLoading: query.isPending,
      isError: query.isError,
      error: query.error,
      refresh: query.refetch,
    }),
    [query.data, query.isPending, query.isError, query.error, query.refetch],
  );

  return (
    <AuthContext.Provider value={value}>
      {children}
      {sessionExpired ? <SessionExpiredDialog onResolved={() => setSessionExpired(false)} /> : null}
    </AuthContext.Provider>
  );
}
