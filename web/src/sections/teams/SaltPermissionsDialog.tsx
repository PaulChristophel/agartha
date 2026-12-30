import React from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import CircularProgress from '@mui/material/CircularProgress';

import { type Team, useSaltGroups } from 'src/hooks/teams/useTeams.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import SaltRules from './SaltRules.tsx';
import { commonName } from './saltRules.ts';

/** Shows what the LDAP groups of a team may run in Salt. */
const SaltPermissionsDialog: React.FC<{ team: Team; onClose: () => void }> = ({
  team,
  onClose,
}) => {
  const { data: groups, error } = useSaltGroups();

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Salt permissions of {team.name}</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Typography variant="body2" sx={{ color: 'text.secondary' }}>
            Salt gives these to the LDAP groups, not to the team. Members who were added by hand
            don’t get them, and members can have more through other groups.
          </Typography>
          {!groups && !error && <CircularProgress color="success" />}
          {error && <Alert severity="error">{errorMessage(error)}</Alert>}
          {groups &&
            team.groups.map((name) => {
              const found = groups.find((group) => commonName(group.name) === commonName(name));
              return (
                <Box key={name}>
                  <Typography sx={{ overflowWrap: 'anywhere' }}>{name}</Typography>
                  {found ? (
                    <SaltRules rules={found.rules} />
                  ) : (
                    <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                      Not in Salt’s external_auth
                    </Typography>
                  )}
                </Box>
              );
            })}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
};

export default SaltPermissionsDialog;
