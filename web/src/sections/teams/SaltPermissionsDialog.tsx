import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import CircularProgress from '@mui/material/CircularProgress';
import FormControlLabel from '@mui/material/FormControlLabel';

import {
  type Team,
  useSaltGroups,
  type SaltGroup,
  isAgarthaGroup,
  useSetSaltGroups,
} from 'src/hooks/teams/useTeams.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import SaltRules from './SaltRules.tsx';
import SourceChip from './SourceChip.tsx';
import { commonName } from './saltRules.ts';

const Rules: React.FC<{ group?: SaltGroup }> = ({ group }) =>
  group ? (
    <SaltRules rules={group.rules} />
  ) : (
    <Typography variant="body2" sx={{ color: 'text.secondary' }}>
      Not in Salt’s external_auth
    </Typography>
  );

/** Shows what the LDAP groups of a team may run in Salt, and chooses what the team itself may. */
const SaltPermissionsDialog: React.FC<{ team: Team; onClose: () => void }> = ({
  team,
  onClose,
}) => {
  const { data: groups, error } = useSaltGroups();
  const save = useSetSaltGroups();
  const [chosen, setChosen] = useState(team.salt_groups);
  const offered = groups?.filter(({ name }) => isAgarthaGroup(name)).map(({ name }) => name) ?? [];
  // Groups that are gone from Salt can still be taken away.
  const names = [...new Set([...offered, ...team.salt_groups])].sort((a, b) => a.localeCompare(b));
  const changed =
    chosen.length !== team.salt_groups.length ||
    chosen.some((name) => !team.salt_groups.includes(name));

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Salt permissions of {team.name}</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          {!groups && !error && <CircularProgress color="success" />}
          {error && <Alert severity="error">{errorMessage(error)}</Alert>}
          {groups && team.groups.length > 0 && (
            <>
              <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                Salt gives these to the LDAP groups, not to the team. Members who were added by hand
                don’t get them, and members can have more through other groups.
              </Typography>
              {team.groups.map((name) => (
                <Box key={name}>
                  <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
                    <Typography sx={{ overflowWrap: 'anywhere' }}>{name}</Typography>
                    <SourceChip group="" />
                  </Stack>
                  <Rules
                    group={groups.find(
                      (group) =>
                        !isAgarthaGroup(group.name) && commonName(group.name) === commonName(name)
                    )}
                  />
                </Box>
              ))}
            </>
          )}
          {(groups || names.length > 0) && (
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              {names.length > 0
                ? 'Everyone in the team gets what you choose here, and the team’s admins decide who that is. New permissions count from the next sign-in. Those who lose some are signed out.'
                : 'To let this team run more, add a group whose name starts with “agartha/” to Salt’s external_auth.'}
            </Typography>
          )}
          {names.map((name) => (
            <Box key={name}>
              <Stack direction="row" sx={{ alignItems: 'center' }}>
                <FormControlLabel
                  label={name}
                  control={
                    <Checkbox
                      size="small"
                      checked={chosen.includes(name)}
                      disabled={save.isPending}
                      onChange={(event) =>
                        setChosen(
                          event.target.checked
                            ? [...chosen, name]
                            : chosen.filter((item) => item !== name)
                        )
                      }
                    />
                  }
                />
                <SourceChip group={name} />
              </Stack>
              {groups && (
                <Box sx={{ pl: 4 }}>
                  <Rules group={groups.find((group) => group.name === name)} />
                </Box>
              )}
            </Box>
          ))}
          {save.error && <Alert severity="error">{errorMessage(save.error)}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>{names.length > 0 ? 'Cancel' : 'Close'}</Button>
        {names.length > 0 && (
          <Button
            variant="contained"
            disabled={!changed || save.isPending}
            onClick={() => save.mutate({ team: team.id, groups: chosen }, { onSuccess: onClose })}
          >
            Save
          </Button>
        )}
      </DialogActions>
    </Dialog>
  );
};

export default SaltPermissionsDialog;
