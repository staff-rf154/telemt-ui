import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { ThemeProvider as GravityThemeProvider } from '@gravity-ui/uikit';

export type ThemeMode = 'light' | 'dark' | 'light-hc' | 'dark-hc' | 'system';
type ResolvedTheme = 'light' | 'dark' | 'light-hc' | 'dark-hc';

type ThemeContextValue = {
  mode: ThemeMode;
  resolved: ResolvedTheme;
  setMode: (mode: ThemeMode) => void;
};

const ThemeContext = createContext<ThemeContextValue | null>(null);
const STORAGE_KEY = 'telemt-ui.theme';

const modes: ThemeMode[] = ['light', 'dark', 'light-hc', 'dark-hc', 'system'];

function readMode(): ThemeMode {
  const stored = localStorage.getItem(STORAGE_KEY) as ThemeMode | null;
  return stored && modes.includes(stored) ? stored : 'light';
}

export function AppThemeProvider({ children }: { children: ReactNode }) {
  const [mode, setModeState] = useState<ThemeMode>(readMode);
  const [systemDark, setSystemDark] = useState(() => window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false);

  useEffect(() => {
    const media = window.matchMedia?.('(prefers-color-scheme: dark)');
    if (!media) return;
    const handler = (event: MediaQueryListEvent) => setSystemDark(event.matches);
    media.addEventListener?.('change', handler);
    return () => media.removeEventListener?.('change', handler);
  }, []);

  const resolved: ResolvedTheme = mode === 'system' ? (systemDark ? 'dark' : 'light') : mode;

  useEffect(() => {
    document.documentElement.dataset.theme = resolved;
  }, [resolved]);

  const setMode = (next: ThemeMode) => {
    localStorage.setItem(STORAGE_KEY, next);
    setModeState(next);
  };

  const value = useMemo(() => ({ mode, resolved, setMode }), [mode, resolved]);
  return (
    <GravityThemeProvider theme={resolved}>
      <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
    </GravityThemeProvider>
  );
}

export function useThemeMode(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) {
    throw new Error('useThemeMode должен использоваться внутри AppThemeProvider');
  }
  return ctx;
}
