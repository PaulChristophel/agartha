import React from 'react';

import Alert from '@mui/material/Alert';

import { type Team } from 'src/hooks/teams/useTeams.ts';

/** Warns whoever changes the members of a team that also gives permissions in Salt. */
const AccessWarning: React.FC<{ team?: Team }> = ({ team }) =>
  team && team.salt_groups.length > 0 ? (
    <Alert severity="warning">
      Everyone in this team may run commands on minions through {team.salt_groups.join(', ')}. Those
      who lose that are signed out.
    </Alert>
  ) : null;

export default AccessWarning;
