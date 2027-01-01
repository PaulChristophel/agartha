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

import { useTeams, useAddTeams, useSaltGroups, isAgarthaGroup } from 'src/hooks/teams/useTeams.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import SaltRules from './SaltRules.tsx';
import { commonName } from './saltRules.ts';

/** Creates teams for groups that have permissions in Salt. */
const SaltGroupsDialog: React.FC<{ onClose: () => void }> = ({ onClose }) => {
  const groups = useSaltGroups();
  const teams = useTeams(true);
  const add = useAddTeams();
  const [chosen, setChosen] = useState<string[]>([]);
  const known = new Set(teams.data?.flatMap((team) => team.groups.map(commonName)));
  const directory = (groups.data ?? []).filter(({ name }) => !isAgarthaGroup(name));
  const missing = directory.filter(({ name }) => !known.has(commonName(name)));
  // Those that have a team by now are no longer in the list.
  const wanted = chosen.filter((group) => missing.some(({ name }) => name === group));
  const error = groups.error ?? teams.error ?? add.error;
  const loaded = groups.data && teams.data;

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Add teams from Salt</DialogTitle>
      <DialogContent>
        <Stack spacing={1}>
          <Typography variant="body2" sx={{ color: 'text.secondary' }}>
            These groups have permissions in Salt but no team yet. Each one you choose becomes a
            team with this LDAP group.
          </Typography>
          {!loaded && !error && <CircularProgress color="success" />}
          {loaded && missing.length === 0 && (
            <Typography>
              {directory.length > 0
                ? 'Every LDAP group in Salt has a team.'
                : 'Salt’s external_auth has no LDAP groups.'}
            </Typography>
          )}
          {loaded &&
            missing.map(({ name, rules }) => (
              <Box key={name}>
                <FormControlLabel
                  label={name}
                  control={
                    <Checkbox
                      size="small"
                      checked={wanted.includes(name)}
                      disabled={add.isPending}
                      onChange={(event) =>
                        setChosen(
                          event.target.checked
                            ? [...wanted, name]
                            : wanted.filter((item) => item !== name)
                        )
                      }
                    />
                  }
                />
                <Box sx={{ pl: 4 }}>
                  <SaltRules rules={rules} />
                </Box>
              </Box>
            ))}
          {error && (
            <Alert severity="error" sx={{ whiteSpace: 'pre-line' }}>
              {errorMessage(error)}
            </Alert>
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
        <Button
          variant="contained"
          disabled={!loaded || wanted.length === 0 || add.isPending}
          onClick={() => add.mutate(wanted, { onSuccess: onClose })}
        >
          Add
        </Button>
      </DialogActions>
    </Dialog>
  );
};

export default SaltGroupsDialog;
