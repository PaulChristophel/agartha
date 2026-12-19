import type { Theme, SxProps } from '@mui/material/styles';

import type { customShadows } from './custom-shadows';

type CustomShadows = ReturnType<typeof customShadows>;

/** The object form of `sx`, which can be spread into other styles. */
export type SxObject = Exclude<
  SxProps<Theme>,
  ((...args: never[]) => unknown) | readonly unknown[] | null
>;

declare module '@mui/material/styles' {
  interface Theme {
    customShadows: CustomShadows;
  }
  interface ThemeOptions {
    customShadows?: CustomShadows;
  }
  interface TypeBackground {
    neutral: string;
  }
  interface PaletteColor {
    lighter?: string;
    darker?: string;
  }
  interface SimplePaletteColorOptions {
    lighter?: string;
    darker?: string;
  }
  interface TypographyVariants {
    fontSecondaryFamily: string;
    fontWeightSemiBold: number;
  }
  interface TypographyVariantsOptions {
    fontSecondaryFamily?: string;
    fontWeightSemiBold?: number;
  }
}
