import { useState, useEffect } from 'react';
import type { Theme } from '@/types/domain';

const STORAGE_KEY = 'sentinel-theme';

export function useTheme() {
  const [theme, setThemeState] = useState<Theme>(() => {
    if (typeof window === 'undefined') return 'dark';
    try {
      const stored = localStorage.getItem(STORAGE_KEY);
      if (stored === 'light' || stored === 'dark') return stored;
    } catch {
      // Storage may be unavailable in private or restricted browser contexts.
    }
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  });

  useEffect(() => {
    const root = document.documentElement;
    root.classList.remove('light-mode');
    root.classList.toggle('dark', theme === 'dark');
    if (theme === 'light') {
      root.classList.add('light-mode');
    }
    try {
      localStorage.setItem(STORAGE_KEY, theme);
    } catch {
      // Keep the in-memory theme usable when persistence is unavailable.
    }
  }, [theme]);

  function toggleTheme() {
    setThemeState((t) => (t === 'dark' ? 'light' : 'dark'));
  }

  return { theme, toggleTheme };
}
