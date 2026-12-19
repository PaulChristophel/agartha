import React, { lazy, useMemo, useState, Suspense } from 'react';

import Box from '@mui/material/Box';
import Stack from '@mui/material/Stack';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import Autocomplete from '@mui/material/Autocomplete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import {
  readText,
  fromBase64,
  pathProblem,
  changedFiles,
  withoutChange,
  type FileChanges,
} from './projectFiles.ts';

const PillarEditor = lazy(() => import('../run/PillarEditor.tsx'));

const AddFileDialog: React.FC<{
  files: string[];
  onAdd: (path: string) => void;
  onClose: () => void;
}> = ({ files, onAdd, onClose }) => {
  const [path, setPath] = useState('');
  const problem = pathProblem(path.trim(), files);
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
            placeholder="roles/web/tasks/main.yml"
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

interface ProjectFilesProps {
  archive: string;
  files: string[];
  entries: string[];
  entry: string;
  changes: FileChanges;
  editable: boolean;
  onEntry: (entry: string) => void;
  onChanges: (changes: FileChanges) => void;
}

/** Shows and edits the files of a project. Changes apply when the playbook is saved. */
const ProjectFiles: React.FC<ProjectFilesProps> = ({
  archive,
  files: storedFiles,
  entries,
  entry,
  changes,
  editable,
  onEntry,
  onChanges,
}) => {
  const [chosen, setChosen] = useState(entry);
  const [adding, setAdding] = useState(false);
  const bytes = useMemo(() => fromBase64(archive), [archive]);

  const files = changedFiles(storedFiles, changes);
  const open = files.includes(chosen) ? chosen : entry;
  const stored = useMemo(
    () => (storedFiles.includes(open) ? readText(bytes, open) : null),
    [bytes, open, storedFiles]
  );
  const text = changes[open] ?? stored;
  const edit = (value: string) =>
    onChanges(value === stored ? withoutChange(changes, open) : { ...changes, [open]: value });

  return (
    <Stack spacing={1}>
      <TextField
        select
        size="small"
        label="Playbook to run"
        value={entry}
        disabled={!editable}
        onChange={(event) => {
          onEntry(event.target.value);
          setChosen(event.target.value);
        }}
      >
        {entries.map((name) => (
          <MenuItem key={name} value={name} disabled={changes[name] === null}>
            {name}
          </MenuItem>
        ))}
      </TextField>
      <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
        <Autocomplete
          disableClearable
          size="small"
          options={files}
          value={open}
          onChange={(_event, path) => setChosen(path)}
          sx={{ flex: '1 1 300px' }}
          renderInput={(params) => <TextField {...params} label={`File (${files.length})`} />}
        />
        {editable && (
          <>
            <Button size="small" onClick={() => setAdding(true)}>
              Add file
            </Button>
            <Button
              size="small"
              color="error"
              disabled={open === entry}
              onClick={() =>
                onChanges(
                  storedFiles.includes(open)
                    ? { ...changes, [open]: null }
                    : withoutChange(changes, open)
                )
              }
            >
              Delete file
            </Button>
          </>
        )}
      </Stack>
      {text === null ? (
        <Alert severity="info">This file isn’t text, so it can’t be shown or edited here.</Alert>
      ) : (
        <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
          <Suspense fallback={<div>Loading editor…</div>}>
            {/* The key keeps Undo from restoring the text of another file. */}
            <PillarEditor
              key={open}
              value={text}
              minHeight="240px"
              plain={!/\.(ya?ml|json)$/i.test(open)}
              readOnly={!editable}
              onChange={edit}
            />
          </Suspense>
        </Box>
      )}
      {Object.keys(changes).length > 0 && (
        <Alert severity="info">
          Not saved yet:
          {Object.entries(changes)
            .sort(([a], [b]) => a.localeCompare(b))
            .map(([path, content]) => (
              <Box key={path} sx={{ overflowWrap: 'anywhere' }}>
                {content === null ? 'Deleted' : storedFiles.includes(path) ? 'Changed' : 'Added'}{' '}
                {path}
                <Button
                  size="small"
                  aria-label={`Undo ${path}`}
                  onClick={() => onChanges(withoutChange(changes, path))}
                >
                  Undo
                </Button>
              </Box>
            ))}
          <Typography variant="body2">
            Save to store them together as a new version. A new playbook can be chosen to run after
            that.
          </Typography>
        </Alert>
      )}
      {adding && (
        <AddFileDialog
          files={files}
          onClose={() => setAdding(false)}
          onAdd={(path) => {
            // Adding back a deleted file restores it.
            onChanges(
              changes[path] === null ? withoutChange(changes, path) : { ...changes, [path]: '' }
            );
            setChosen(path);
            setAdding(false);
          }}
        />
      )}
    </Stack>
  );
};

export default ProjectFiles;
