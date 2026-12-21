import React from 'react';

import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import MenuItem from '@mui/material/MenuItem';
import Checkbox from '@mui/material/Checkbox';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import FormControlLabel from '@mui/material/FormControlLabel';

import { useTeams, type Sharing, type TeamRole, type TeamShare } from 'src/hooks/teams/useTeams.ts';

import { useSession } from 'src/api/session.ts';

interface SharingFieldsProps {
  value: Sharing;
  /** What sharing with everyone means. */
  label?: string;
  /** Whether teams can only use it, not edit it. */
  useOnly?: boolean;
  /** Only the owner and superusers can change this. */
  disabled?: boolean;
  onChange: (value: Sharing) => void;
}

/** Chooses who may use something, and which teams may edit it. */
const SharingFields: React.FC<SharingFieldsProps> = ({
  value,
  label = 'Share with everyone',
  useOnly = false,
  disabled = false,
  onChange,
}) => {
  const { data: teams = [] } = useTeams(useSession().authUser?.is_superuser === true);
  const others = teams.filter(({ id }) => !value.teams.some(({ team_id }) => team_id === id));
  const setTeams = (changed: TeamShare[]) => onChange({ ...value, teams: changed });

  return (
    <Stack spacing={1}>
      <FormControlLabel
        control={
          <Checkbox
            checked={value.shared}
            disabled={disabled}
            onChange={(event) => onChange({ ...value, shared: event.target.checked })}
          />
        }
        label={label}
      />
      {value.teams.map((share) => (
        <Stack key={share.team_id} direction="row" spacing={1} sx={{ alignItems: 'center' }}>
          <Typography sx={{ flex: 1, overflowWrap: 'anywhere' }}>{share.team}</Typography>
          <TextField
            select
            size="small"
            label={`Role of ${share.team}`}
            value={share.role}
            disabled={disabled}
            onChange={(event) =>
              setTeams(
                value.teams.map((item) =>
                  item === share ? { ...item, role: event.target.value as TeamRole } : item
                )
              )
            }
            sx={{ minWidth: 180 }}
          >
            <MenuItem value="use">Can use</MenuItem>
            {!useOnly && <MenuItem value="edit">Can use and edit</MenuItem>}
          </TextField>
          {!disabled && (
            <Button
              size="small"
              color="error"
              aria-label={`Stop sharing with ${share.team}`}
              onClick={() => setTeams(value.teams.filter((item) => item !== share))}
            >
              Remove
            </Button>
          )}
        </Stack>
      ))}
      {!disabled && others.length > 0 && (
        <TextField
          select
          size="small"
          label="Share with a team"
          value=""
          onChange={(event) => {
            const team = others.find(({ id }) => id === Number(event.target.value));
            if (team) {
              setTeams([...value.teams, { team_id: team.id, team: team.name, role: 'use' }]);
            }
          }}
        >
          {others.map(({ id, name }) => (
            <MenuItem key={id} value={id}>
              {name}
            </MenuItem>
          ))}
        </TextField>
      )}
      {disabled && (
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          Only the owner can change with whom this is shared.
        </Typography>
      )}
    </Stack>
  );
};

export default SharingFields;
