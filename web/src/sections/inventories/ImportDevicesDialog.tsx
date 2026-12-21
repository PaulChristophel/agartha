import React, { useState } from 'react';
import { useMutation } from '@tanstack/react-query';

import Alert from '@mui/material/Alert';
import Radio from '@mui/material/Radio';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import FormLabel from '@mui/material/FormLabel';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import RadioGroup from '@mui/material/RadioGroup';
import FormControl from '@mui/material/FormControl';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';

import { parseInventory, type DeviceList } from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { keyFiles, withoutKeyFiles } from './deviceList.ts';

/** Reads devices from an Ansible inventory, such as one from Tower. */
const ImportDevicesDialog: React.FC<{
  onImport: (list: DeviceList) => void;
  onClose: () => void;
}> = ({ onImport, onClose }) => {
  const [content, setContent] = useState('');
  const [keepPaths, setKeepPaths] = useState(false);
  const read = useMutation({ mutationFn: parseInventory });
  const paths = read.data ? keyFiles(read.data) : [];
  const change = (text: string) => {
    read.reset();
    setContent(text);
  };
  return (
    <Dialog open fullWidth maxWidth="md" onClose={onClose}>
      <DialogTitle>Import devices</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Typography>
            Paste an Ansible inventory in INI, YAML or JSON format, or choose its file. To get one
            out of Ansible Tower or AWX, open{' '}
            <code>/api/v2/inventories/&lt;id&gt;/script/?hostvars=1&amp;format=json</code> there
            while you’re signed in.
          </Typography>
          <Button component="label" variant="outlined" sx={{ alignSelf: 'flex-start' }}>
            Choose file
            <input
              hidden
              type="file"
              aria-label="Inventory file"
              onChange={(event) => void event.target.files?.[0]?.text().then(change)}
            />
          </Button>
          <TextField
            multiline
            minRows={8}
            maxRows={18}
            label="Inventory"
            value={content}
            placeholder={'[displays]\npi-lobby ansible_host=192.0.2.10 ansible_user=pi'}
            onChange={(event) => change(event.target.value)}
            slotProps={{
              htmlInput: { spellCheck: false, style: { fontFamily: 'monospace' } },
              inputLabel: { shrink: true },
            }}
          />
          {read.error && <Alert severity="error">{errorMessage(read.error)}</Alert>}
          {read.data && (
            <Alert severity="info">
              Found {read.data.devices.length}{' '}
              {read.data.devices.length === 1 ? 'device' : 'devices'}:{' '}
              {read.data.devices
                .slice(0, 10)
                .map(({ name }) => name)
                .join(', ')}
              {read.data.devices.length > 10 && ', …'}. Devices with the same name are replaced.
            </Alert>
          )}
          {paths.length > 0 && (
            <FormControl>
              <FormLabel id="key-files">
                The inventory names files with SSH keys: {paths.slice(0, 5).join(', ')}
                {paths.length > 5 && ', …'}. The keys themselves aren’t in it.
              </FormLabel>
              <RadioGroup
                aria-labelledby="key-files"
                value={keepPaths ? 'keep' : 'credentials'}
                onChange={(_, value) => setKeepPaths(value === 'keep')}
              >
                <FormControlLabel
                  value="credentials"
                  control={<Radio />}
                  label="Use SSH keys from the Credentials page, and leave out these paths"
                />
                <FormControlLabel
                  value="keep"
                  control={<Radio />}
                  label="Keep the paths, because the files are on the runner"
                />
              </RadioGroup>
            </FormControl>
          )}
          {read.data && read.data.warnings.length > 0 && (
            <Alert severity="warning">
              {read.data.warnings.map((warning) => (
                <div key={warning}>{warning}</div>
              ))}
            </Alert>
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cancel</Button>
        {read.data ? (
          <Button
            variant="contained"
            onClick={() => {
              const { warnings: _shown, ...list } = read.data;
              onImport(keepPaths ? list : withoutKeyFiles(list));
            }}
          >
            Add to the list
          </Button>
        ) : (
          <Button
            variant="contained"
            disabled={!content.trim() || read.isPending}
            onClick={() => read.mutate(content)}
          >
            Read
          </Button>
        )}
      </DialogActions>
    </Dialog>
  );
};

export default ImportDevicesDialog;
