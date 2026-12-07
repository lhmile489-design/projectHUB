import { createContext, useContext } from "react";

import type { ConnectionStatus } from "./events";

export interface ConnectionValue {
  status: ConnectionStatus;
  canSave: boolean;
  reconnected: boolean;
}

export const RealtimeContext = createContext<ConnectionValue>({
  status: "idle",
  canSave: true,
  reconnected: false,
});

export function useConnection(): ConnectionValue {
  return useContext(RealtimeContext);
}

export function useSaveDisabled(disabled = false): boolean {
  const { canSave } = useConnection();
  return disabled || !canSave;
}
