import { forwardRef } from 'react';
import { Icon, type IconProps } from '@iconify/react';

import Box from '@mui/material/Box';

import type { SxObject } from 'src/theme/types';

// ----------------------------------------------------------------------

interface IconifyProps extends Omit<IconProps, 'ref' | 'width' | 'color'> {
  width?: number;
  sx?: SxObject;
}

const Iconify = forwardRef<SVGSVGElement, IconifyProps>(
  ({ icon, width = 20, sx, ...other }, ref) => (
    <Box
      ref={ref}
      component={Icon}
      className="component-iconify"
      icon={icon}
      sx={{ width, height: width, ...sx }}
      {...other}
    />
  )
);

export default Iconify;
