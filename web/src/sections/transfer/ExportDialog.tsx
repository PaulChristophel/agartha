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

import { useSavedJobs } from 'src/hooks/savedJobs/useSavedJobs.ts';
import { usePlaybooks } from 'src/hooks/playbooks/usePlaybooks.ts';
import { useInventories } from 'src/hooks/inventories/useInventories.ts';
import { useExport, type ExportChoice } from 'src/hooks/transfer/useTransfer.ts';

import { downloadBlob } from 'src/utils/downloadBlob.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

interface Thing {
  id: number;
  name: string;
  owner: string;
}

const ExportDialog: React.FC<{ onClose: () => void }> = ({ onClose }) => {
  const username = useSession().authUser?.username;
  const jobs = useSavedJobs();
  const playbooks = usePlaybooks();
  const inventories = useInventories();
  const write = useExport();
  const [changed, setChanged] = useState<Partial<ExportChoice>>({});

  const groups: { kind: keyof ExportChoice; title: string; things: Thing[] }[] = [
    { kind: 'jobs', title: 'Saved jobs', things: jobs.data ?? [] },
    { kind: 'playbooks', title: 'Playbooks', things: playbooks.data ?? [] },
    { kind: 'inventories', title: 'Inventories', things: inventories.data ?? [] },
  ];
  const chosen = Object.fromEntries(
    groups.map(({ kind, things }) => [
      kind,
      // What others own is left out at first.
      changed[kind] ?? things.filter(({ owner }) => owner === username).map(({ id }) => id),
    ])
  ) as unknown as ExportChoice;
  const loading = jobs.isPending || playbooks.isPending || inventories.isPending;
  const failure = jobs.error ?? playbooks.error ?? inventories.error ?? write.error;
  const nothing = groups.every(({ kind }) => chosen[kind].length === 0);

  const save = () =>
    write.mutate(chosen, {
      onSuccess: (text) => {
        downloadBlob(new Blob([text], { type: 'application/yaml' }), 'agartha.yaml');
        onClose();
      },
    });

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Export</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Typography>
            Saves a YAML file to import into another Agartha or to keep in Git. Whatever a job needs
            comes along. Credentials don’t: the file only names them.
          </Typography>
          {loading && <CircularProgress color="success" />}
          {groups
            .filter(({ things }) => things.length > 0)
            .map(({ kind, title, things }) => {
              const all = chosen[kind].length === things.length;
              return (
                <Box key={kind} role="group" aria-label={title}>
                  <FormControlLabel
                    control={
                      <Checkbox
                        checked={all}
                        indeterminate={!all && chosen[kind].length > 0}
                        onChange={() =>
                          setChanged({ ...changed, [kind]: all ? [] : things.map(({ id }) => id) })
                        }
                      />
                    }
                    label={<Typography variant="subtitle2">{title}</Typography>}
                  />
                  <Stack sx={{ pl: 3 }}>
                    {things.map(({ id, name, owner }) => (
                      <FormControlLabel
                        key={id}
                        control={
                          <Checkbox
                            size="small"
                            checked={chosen[kind].includes(id)}
                            onChange={(event) =>
                              setChanged({
                                ...changed,
                                [kind]: event.target.checked
                                  ? [...chosen[kind], id]
                                  : chosen[kind].filter((other) => other !== id),
                              })
                            }
                          />
                        }
                        label={owner === username ? name : `${name} (${owner})`}
                      />
                    ))}
                  </Stack>
                </Box>
              );
            })}
          <Alert severity="info">
            Commands and variables are written out as they are, so check them for passwords before
            you share the file.
          </Alert>
          {failure && <Alert severity="error">{errorMessage(failure)}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cancel</Button>
        <Button variant="contained" disabled={loading || nothing || write.isPending} onClick={save}>
          Export
        </Button>
      </DialogActions>
    </Dialog>
  );
};

export default ExportDialog;
