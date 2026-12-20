import { useMemo, useEffect } from 'react';

import CssBaseline from '@mui/material/CssBaseline';
import useMediaQuery from '@mui/material/useMediaQuery';
import { createTheme, ThemeProvider as MUIThemeProvider } from '@mui/material/styles';

import { usePreferences } from 'src/api/preferences.ts';

import './types';
import { palette } from './palette';
import { shadows } from './shadows';
import { overrides } from './overrides';
import { typography } from './typography';
import { customShadows } from './custom-shadows';

// ----------------------------------------------------------------------

export default function ThemeProvider({ children }: { children?: React.ReactNode }) {
  const { theme: choice } = usePreferences();
  const deviceIsDark = useMediaQuery('(prefers-color-scheme: dark)', { noSsr: true });
  const mode = choice === 'dark' || (choice === 'system' && deviceIsDark) ? 'dark' : 'light';

  useEffect(() => {
    // index.html sets this until the theme is ready.
    document.documentElement.style.backgroundColor = '';
  }, []);

  const memoizedValue = useMemo(
    () => ({
      palette: palette(mode),
      typography,
      shadows: shadows(mode),
      customShadows: customShadows(mode),
      shape: { borderRadius: 8 },
    }),
    [mode]
  );

  const theme = createTheme(memoizedValue);

  theme.components = {
    ...theme.components,
    ...overrides(theme),
  };

  return (
    <MUIThemeProvider theme={theme}>
      <CssBaseline enableColorScheme />
      {children}
    </MUIThemeProvider>
  );
}
