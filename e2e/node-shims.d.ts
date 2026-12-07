declare module "node:child_process" {
  export interface ChildProcess {
    pid?: number;
    kill(): boolean;
  }

  export function execFileSync(
    file: string,
    args?: string[],
    options?: { cwd?: string; encoding?: string; stdio?: string },
  ): string;

  export function spawn(
    file: string,
    args?: string[],
    options?: {
      cwd?: string;
      env?: Record<string, string | undefined>;
      stdio?: string;
      windowsHide?: boolean;
    },
  ): ChildProcess;
}

declare module "node:fs" {
  const fs: {
    rmSync(path: string, options?: { recursive?: boolean; force?: boolean }): void;
    mkdirSync(path: string, options?: { recursive?: boolean }): void;
  };
  export default fs;
}

declare module "node:path" {
  const path: {
    join(...parts: string[]): string;
    resolve(...parts: string[]): string;
    dirname(value: string): string;
  };
  export default path;
}

declare module "node:url" {
  export function fileURLToPath(url: string | URL): string;
}

declare const process: {
  platform: string;
  env: Record<string, string | undefined>;
};
