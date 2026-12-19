import { forwardRef } from 'react';

import { useTheme } from '@mui/material/styles';
import Box, { type BoxProps } from '@mui/material/Box';

import type { SxObject } from 'src/theme/types';

import { StyledLabel, type LabelColor, type LabelVariant } from './styles';

// ----------------------------------------------------------------------

interface LabelProps extends Omit<BoxProps, 'ref' | 'sx' | 'color'> {
  color?: LabelColor;
  variant?: LabelVariant;
  startIcon?: React.ReactNode;
  endIcon?: React.ReactNode;
  sx?: SxObject;
}

const Label = forwardRef<HTMLElement, LabelProps>(
  ({ children, color = 'default', variant = 'soft', startIcon, endIcon, sx, ...other }, ref) => {
    const theme = useTheme();

    const iconStyles = {
      width: 16,
      height: 16,
      '& svg, img': { width: 1, height: 1, objectFit: 'cover' },
    } as const;

    return (
      <StyledLabel
        ref={ref}
        component="span"
        ownerState={{ color, variant }}
        sx={{
          ...(startIcon && { pl: 0.75 }),
          ...(endIcon && { pr: 0.75 }),
          ...sx,
        }}
        theme={theme}
        {...other}
      >
        {startIcon && <Box sx={{ mr: 0.75, ...iconStyles }}> {startIcon} </Box>}

        {children}

        {endIcon && <Box sx={{ ml: 0.75, ...iconStyles }}> {endIcon} </Box>}
      </StyledLabel>
    );
  }
);

export default Label;
