import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { pathProblem } from '../playbooks/projectFiles.ts';
import { unpack, MAX_FILE, toContent, formatSize, type Edits } from './trees.ts';

interface UploadDialogProps {
  uploads: File[];
  /** The files that are there already. */
  files: string[];
  onAdd: (edits: Edits) => void;
  onClose: () => void;
}

/** Asks where uploaded files go, and whether to unpack a zip file. */
const UploadDialog: React.FC<UploadDialogProps> = ({ uploads, files, onAdd, onClose }) => {
  const zip = uploads.length === 1 && /\.zip$/i.test(uploads[0].name);
  const [unpacking, setUnpacking] = useState(zip);
  // States find each other next to init.sls, and other files are easier to tell apart in a folder.
  const [folder, setFolder] = useState(
    zip || uploads.some(({ name }) => name.endsWith('.sls')) ? '' : 'files'
  );
  const [error, setError] = useState('');

  const prefix = folder.trim().replace(/^\/+|\/+$/g, '');
  const pathOf = (name: string) => (prefix ? `${prefix}/${name}` : name);

  const add = async () => {
    setError('');
    try {
      const contents: Record<string, Uint8Array<ArrayBuffer>> = {};
      for (const file of uploads) {
        if (!unpacking && file.size > MAX_FILE) {
          throw new Error(`${file.name} is larger than 2 MB.`);
        }
        const data = new Uint8Array(await file.arrayBuffer());
        Object.assign(contents, unpacking ? unpack(data) : { [file.name]: data });
      }
      const edits: Edits = {};
      for (const [name, data] of Object.entries(contents)) {
        const path = pathOf(name);
        const problem = pathProblem(
          path,
          files.filter((file) => file !== path),
          'files/logo.png'
        );
        if (problem) throw new Error(`${path}: ${problem}`);
        edits[path] = toContent(data);
      }
      onAdd(edits);
    } catch (problem) {
      setError(errorMessage(problem));
    }
  };

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void add();
        }}
      >
        <DialogTitle>Upload files</DialogTitle>
        <DialogContent>
          {uploads.map(({ name, size }) => (
            <Typography key={name} variant="body2" sx={{ overflowWrap: 'anywhere' }}>
              {name}, {formatSize(size)}
              {!unpacking && files.includes(pathOf(name)) && ' (replaces the one that is there)'}
            </Typography>
          ))}
          {zip && (
            <FormControlLabel
              control={
                <Checkbox
                  checked={unpacking}
                  onChange={(event) => setUnpacking(event.target.checked)}
                />
              }
              label="Unpack the zip file"
            />
          )}
          <TextField
            fullWidth
            label="Folder"
            value={folder}
            helperText="Where the files go. Leave it empty to put them next to init.sls."
            onChange={(event) => setFolder(event.target.value)}
            sx={{ my: 2 }}
          />
          <Box role="status">{error && <Alert severity="error">{error}</Alert>}</Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="contained">
            Add
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default UploadDialog;
