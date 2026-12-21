import React, { lazy, Suspense } from 'react';

import Box from '@mui/material/Box';
import Typography from '@mui/material/Typography';

import { readVariables } from './variables.ts';

const PillarEditor = lazy(() => import('../run/PillarEditor.tsx'));

const VariablesField: React.FC<{
  label: string;
  value: string;
  onChange: (value: string) => void;
}> = ({ label, value, onChange }) => {
  const { error } = readVariables(value);
  return (
    <Box>
      <Typography variant="subtitle2">{label} (YAML or JSON)</Typography>
      <Suspense fallback={<div>Loading editor…</div>}>
        <PillarEditor value={value} onChange={onChange} minHeight="80px" />
      </Suspense>
      <Typography variant="caption" color={error ? 'error' : 'textSecondary'}>
        {error || 'Everyone who can use the inventory sees these, so put passwords in credentials.'}
      </Typography>
    </Box>
  );
};

export default VariablesField;
