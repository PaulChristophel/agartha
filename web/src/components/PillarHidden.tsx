import type { ReactNode } from 'react';

import Alert from '@mui/material/Alert';

import HelpLink from './HelpLink.tsx';

/** Says why pillar is missing, where the server marks it as hidden. */
export default function PillarHidden({ children }: { children: ReactNode }) {
  return (
    <Alert severity="info" sx={{ mb: 1 }}>
      {children} <HelpLink to="permissions#why-is-pillar-hidden">Why?</HelpLink>
    </Alert>
  );
}
