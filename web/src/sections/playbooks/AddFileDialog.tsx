import React, { useState } from 'react';

import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import { pathProblem } from './projectFiles.ts';

/** Asks for the path of a new file. */
const AddFileDialog: React.FC<{
  files: string[];
  example: string;
  onAdd: (path: string) => void;
  onClose: () => void;
}> = ({ files, example, onAdd, onClose }) => {
  const [path, setPath] = useState('');
  const problem = pathProblem(path.trim(), files, example);
  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (!problem) onAdd(path.trim());
        }}
      >
        <DialogTitle>Add a file</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            fullWidth
            label="Path"
            placeholder={example}
            value={path}
            error={path.trim() !== '' && problem !== ''}
            helperText={(path.trim() && problem) || 'New folders are created as needed.'}
            onChange={(event) => setPath(event.target.value)}
            sx={{ my: 1 }}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={problem !== ''}>
            Add
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default AddFileDialog;
