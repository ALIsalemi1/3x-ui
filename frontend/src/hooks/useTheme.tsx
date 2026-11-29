import { createContext, useCallback, useContext, useLayoutEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { theme as antdTheme } from 'antd';
import type { ThemeConfig } from 'antd';
import '@/styles/atelier.css';

export const PANEL_ACCENTS = {
  ocean: '#1675e8',
  lagoon: '#008b82',
  violet: '#7957d5',
  rose: '#c7446c',
  amber: '#ae6500',
} as const;
export type PanelAccent = keyof typeof PANEL_ACCENTS;
const storedAccent = localStorage.getItem('panel-accent') || 'ocean';
const initialAccent: PanelAccent =
  storedAccent in PANEL_ACCENTS ? (storedAccent as PanelAccent) : 'ocean';

const STORAGE_DARK = 'dark-mode';
const STORAGE_ULTRA = 'isUltraDarkThemeEnabled';

function readBool(key: string, fallback: boolean): boolean {
  const raw = localStorage.getItem(key);
  if (raw === null) return fallback;
  return raw === 'true';
}

function applyDom(isDark: boolean, isUltra: boolean) {
  document.body.classList.remove('dark', 'light');
  document.body.classList.add(isDark ? 'dark' : 'light');
  // Native scrollbars read color-scheme, not the body class.
  document.documentElement.style.colorScheme = isDark ? 'dark' : 'light';
  if (isUltra) {
    document.documentElement.setAttribute('data-theme', 'ultra-dark');
  } else {
    document.documentElement.removeAttribute('data-theme');
  }
  const msg = document.getElementById('message');
  if (msg) {
    msg.classList.remove('dark', 'light');
    msg.classList.add(isDark ? 'dark' : 'light');
  }
}

// module load so the document is in the right theme before React mounts.
const initialDark = readBool(STORAGE_DARK, true);
const initialUltra = readBool(STORAGE_ULTRA, false);
applyDom(initialDark, initialUltra);

const DARK_TOKENS = {
  colorBgBase: '#0b1220',
  colorBgLayout: '#0b1220',
  colorBgContainer: '#121e30',
  colorBgElevated: '#1a2940',
  colorText: '#edf2fa',
  colorTextSecondary: '#b1bfd3',
  colorTextTertiary: '#879ab5',
  colorTextPlaceholder: '#879ab5',
  colorBorder: '#2c3c54',
  colorBorderSecondary: '#23324a',
};
const ULTRA_DARK_TOKENS = {
  ...DARK_TOKENS,
  colorBgBase: '#060b14',
  colorBgLayout: '#060b14',
  colorBgContainer: '#0d1726',
  colorBgElevated: '#142238',
};
const DARK_LAYOUT_TOKENS = {
  bodyBg: '#0b1220',
  headerBg: '#0d1727',
  headerColor: '#ffffff',
  footerBg: '#0b1220',
  siderBg: '#0d1727',
  triggerBg: '#18263b',
  triggerColor: '#ffffff',
};
const ULTRA_DARK_LAYOUT_TOKENS = {
  bodyBg: '#060b14',
  headerBg: '#080f1c',
  headerColor: '#ffffff',
  footerBg: '#060b14',
  siderBg: '#080f1c',
  triggerBg: '#142238',
  triggerColor: '#ffffff',
};
const DARK_MENU_TOKENS = {
  darkItemBg: 'transparent',
  darkSubMenuItemBg: 'transparent',
  darkPopupBg: '#142238',
  darkItemColor: '#aebdd2',
  darkItemSelectedColor: '#edf4ff',
};
const ULTRA_DARK_MENU_TOKENS = {
  ...DARK_MENU_TOKENS,
  darkPopupBg: '#0d1726',
};
const DARK_CARD_TOKENS = {
  colorBorderSecondary: '#2a3a52',
};
const ULTRA_DARK_CARD_TOKENS = {
  colorBorderSecondary: '#202f45',
};
const STATISTIC_TOKENS = {
  contentFontSize: 17,
  titleFontSize: 11,
};
const LIGHT_CONTRAST_TOKENS = {
  colorTextDescription: 'rgba(0, 0, 0, 0.58)',
  colorTextTertiary: 'rgba(0, 0, 0, 0.58)',
  colorTextPlaceholder: '#767676',
  colorError: '#cf1322',
  colorErrorText: '#cf1322',
  colorSuccessText: '#237804',
};
const LIGHT_BUTTON_TOKENS = {
  colorPrimary: '#0958d9',
  colorPrimaryHover: '#2468e5',
  colorPrimaryActive: '#073ea8',
};

// hashed:false drops the `:where(.css-<hash>)` wrapper antd puts around every
// rule. It costs nothing in specificity - `:where()` contributes zero, so the
// panel's own `.ant-*` overrides still win - and it removes roughly 5,700
// wrappers, 16% of the generated stylesheet, from what the browser has to parse.
//
// cssVar.key pins the CSS-variable scope. Every panel page mounts its own
// ConfigProvider (there is no root one), and without a fixed key each mints a
// fresh useId-derived scope, so navigating re-serialises and re-injects the whole
// token block under a new class instead of reusing the one already in the head.
const SHARED_STYLE_CONFIG = {
  hashed: false,
  cssVar: { key: 'xui' },
} as const;

export function buildAntdThemeConfig(
  isDark: boolean,
  isUltra: boolean,
  accent: PanelAccent = 'ocean',
  compact = false,
): ThemeConfig {
  const sharedTokens = {
    colorPrimary: isDark && accent === 'ocean' ? '#9cbeef' : PANEL_ACCENTS[accent],
    colorInfo: isDark && accent === 'ocean' ? '#9cbeef' : PANEL_ACCENTS[accent],
    colorSuccess: '#119b7a',
    colorWarning: '#df9b26',
    borderRadius: 10,
    borderRadiusLG: 18,
    fontFamily: 'Manrope, Vazirmatn, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
    controlHeight: compact ? 30 : 38,
  };

  if (!isDark) {
    return {
      ...SHARED_STYLE_CONFIG,
      algorithm: antdTheme.defaultAlgorithm,
      token: { colorBgLayout: '#edf1f7', ...LIGHT_CONTRAST_TOKENS, ...sharedTokens },
      components: {
        Statistic: STATISTIC_TOKENS,
        Button: accent === 'ocean' ? LIGHT_BUTTON_TOKENS : {},
      },
    };
  }
  return {
    ...SHARED_STYLE_CONFIG,
    algorithm: antdTheme.darkAlgorithm,
    token: { ...(isUltra ? ULTRA_DARK_TOKENS : DARK_TOKENS), ...sharedTokens },
    components: {
      Layout: isUltra ? ULTRA_DARK_LAYOUT_TOKENS : DARK_LAYOUT_TOKENS,
      Menu: isUltra ? ULTRA_DARK_MENU_TOKENS : DARK_MENU_TOKENS,
      Card: isUltra ? ULTRA_DARK_CARD_TOKENS : DARK_CARD_TOKENS,
      Statistic: STATISTIC_TOKENS,
      Button: { primaryColor: accent === 'ocean' ? '#0b1729' : '#ffffff', fontWeight: 600 },
      Table: { headerBg: '#17253a', headerColor: '#aebdd2', rowHoverBg: '#1b2c44' },
    },
  };
}

export function pauseAnimationsUntilLeave(elementId: string): void {
  document.documentElement.setAttribute('data-theme-animations', 'off');
  const el = document.getElementById(elementId);
  if (!el) return;
  const restore = () => {
    document.documentElement.removeAttribute('data-theme-animations');
    el.removeEventListener('mouseleave', restore);
    el.removeEventListener('touchend', restore);
  };
  el.addEventListener('mouseleave', restore);
  el.addEventListener('touchend', restore);
}

interface ThemeContextValue {
  accent: PanelAccent;
  setAccent: (accent: PanelAccent) => void;
  compact: boolean;
  setCompact: (compact: boolean) => void;
  isDark: boolean;
  isUltra: boolean;
  toggleTheme: () => void;
  toggleUltra: () => void;
  antdThemeConfig: ThemeConfig;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [accent, setAccent] = useState<PanelAccent>(initialAccent);
  const [compact, setCompact] = useState(() => readBool('panel-compact', false));
  useLayoutEffect(() => {
    localStorage.setItem('panel-accent', accent);
    localStorage.setItem('panel-compact', String(compact));
    document.documentElement.style.setProperty('--panel-accent', PANEL_ACCENTS[accent]);
  }, [accent, compact]);
  const [isDark, setIsDark] = useState<boolean>(initialDark);
  const [isUltra, setIsUltra] = useState<boolean>(initialUltra);

  useLayoutEffect(() => {
    applyDom(isDark, isUltra);
    localStorage.setItem(STORAGE_DARK, String(isDark));
    localStorage.setItem(STORAGE_ULTRA, String(isUltra));
  }, [isDark, isUltra]);

  const toggleTheme = useCallback(() => setIsDark((v) => !v), []);
  const toggleUltra = useCallback(() => setIsUltra((v) => !v), []);

  const antdThemeConfig = useMemo(
    () => buildAntdThemeConfig(isDark, isUltra, accent, compact),
    [isDark, isUltra, accent, compact],
  );

  const value = useMemo<ThemeContextValue>(
    () => ({
      isDark,
      isUltra,
      toggleTheme,
      toggleUltra,
      antdThemeConfig,
      accent,
      setAccent,
      compact,
      setCompact,
    }),
    [isDark, isUltra, toggleTheme, toggleUltra, antdThemeConfig, accent, compact],
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) throw new Error('useTheme must be used inside <ThemeProvider>');
  return ctx;
}
