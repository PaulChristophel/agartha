import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import { useImportPlaybook, type ImportedPlaybook } from 'src/hooks/playbooks/usePlaybooks.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

interface ImportDialogProps {
  onImport: (playbook: ImportedPlaybook) => void;
  onClose: () => void;
}

const ImportDialog: React.FC<ImportDialogProps> = ({ onImport, onClose }) => {
  const [url, setUrl] = useState('');
  const importPlaybook = useImportPlaybook();

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    importPlaybook.mutate(
      { url: url.trim() },
      {
        onSuccess: (playbook) => {
          onImport(playbook);
          onClose();
        },
      }
    );
  };

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>Import from Git</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            fullWidth
            label="Address"
            placeholder="https://github.com/owner/repository"
            helperText="A public repository, a folder in one, or a single playbook file, on GitHub or GitLab. Nothing is stored until you save. To get later changes too, follow the repository instead."
            value={url}
            onChange={(event) => setUrl(event.target.value)}
            sx={{ my: 1 }}
          />
          {importPlaybook.error && (
            <Alert severity="error">{errorMessage(importPlaybook.error)}</Alert>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            variant="contained"
            disabled={!url.trim() || importPlaybook.isPending}
          >
            Import
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default ImportDialog;
