import { createContext, useContext } from "react";

import type { Bootstrap } from "@/api/types";

export interface AuthContextValue {
  bootstrap: Bootstrap | undefined;
  isLoading: boolean;
  isError: boolean;
  error: Error | null;
  refresh: () => Promise<unknown>;
}

export const AuthContext = createContext<AuthContextValue | null>(null);

export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) {
    throw new Error("useAuth must be used within AuthProvider");
  }
  return value;
}
