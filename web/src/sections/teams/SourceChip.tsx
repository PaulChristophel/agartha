import React from 'react';

import Chip from '@mui/material/Chip';

import { isAgarthaGroup } from 'src/hooks/teams/useTeams.ts';

/** Tells who decides on the members of a group: the directory that Salt asks, or Agartha. */
const SourceChip: React.FC<{ group: string; label?: string }> = ({ group, label }) => {
  const agartha = isAgarthaGroup(group);
  return (
    <Chip
      size="small"
      variant="outlined"
      color={agartha ? 'secondary' : 'primary'}
      label={label ?? (agartha ? 'Agartha' : 'Salt')}
    />
  );
};

export default SourceChip;
