import React from 'react';

import Chip from '@mui/material/Chip';

import type { Sharing } from 'src/hooks/teams/useTeams.ts';

interface SharingChipsProps extends Sharing {
  /** Who changed it last, if that wasn’t the owner. */
  editedBy?: string;
}

/** Shows with whom something is shared. */
const SharingChips: React.FC<SharingChipsProps> = ({ shared, teams, editedBy }) => (
  <>
    {shared && <Chip size="small" label="Shared" sx={{ ml: 1 }} />}
    {teams.map(({ team_id, team, role }) => (
      <Chip
        key={team_id}
        size="small"
        variant="outlined"
        label={team}
        title={role === 'edit' ? `${team} can use and edit it` : `${team} can use it`}
        sx={{ ml: 1 }}
      />
    ))}
    {editedBy && (
      <Chip
        size="small"
        color="warning"
        label={`Changed by ${editedBy}`}
        title="Schedules, webhooks and API tokens can’t use it until the owner saves it."
        sx={{ ml: 1 }}
      />
    )}
  </>
);

export default SharingChips;
