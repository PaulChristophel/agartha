import React from 'react';

import Box from '@mui/material/Box';
import Typography from '@mui/material/Typography';

import { readRules } from './saltRules.ts';

/** Shows what a group may run in Salt. */
const SaltRules: React.FC<{ rules: unknown }> = ({ rules }) => {
  const read = readRules(rules);
  if (read.length === 0) {
    return (
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        No permissions
      </Typography>
    );
  }
  return (
    <Box component="ul" sx={{ m: 0, pl: 2.5 }}>
      {read.map(({ target, functions }, index) => (
        <Typography
          key={index}
          component="li"
          variant="body2"
          sx={{ color: 'text.secondary', overflowWrap: 'anywhere' }}
        >
          <strong>{target}:</strong> {functions.join(', ') || 'nothing'}
        </Typography>
      ))}
    </Box>
  );
};

export default SaltRules;
