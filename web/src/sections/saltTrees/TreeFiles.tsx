import React, { lazy, useMemo, useState, Suspense } from 'react';

import Box from '@mui/material/Box';
import Stack from '@mui/material/Stack';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import Autocomplete from '@mui/material/Autocomplete';

import { downloadBlob } from 'src/utils/downloadBlob.ts';

import UploadDialog from './UploadDialog.tsx';
import AddFileDialog from '../playbooks/AddFileDialog.tsx';
import { readFile, fromBase64 } from '../playbooks/projectFiles.ts';
import { stateName, toContent, formatSize, type Edits } from './trees.ts';

const PillarEditor = lazy(() => import('../run/PillarEditor.tsx'));

interface TreeFilesProps {
  /** The name of the states. */
  name: string;
  saltenv: string;
  /** A zip file in base64 with the stored files, or empty. */
  archive: string;
  files: string[];
  edits: Edits;
  editable: boolean;
  onEdits: (edits: Edits) => void;
}

const without = (edits: Edits, path: string): Edits =>
  Object.fromEntries(Object.entries(edits).filter(([name]) => name !== path));

/** Shows and edits states and the files that they use. Changes apply when they are saved. */
const TreeFiles: React.FC<TreeFilesProps> = ({
  name,
  saltenv,
  archive,
  files: storedFiles,
  edits,
  editable,
  onEdits,
}) => {
  const [chosen, setChosen] = useState('init.sls');
  const [adding, setAdding] = useState(false);
  const [uploads, setUploads] = useState<File[]>([]);
  const bytes = useMemo(() => fromBase64(archive), [archive]);

  const files = [...new Set([...storedFiles, ...Object.keys(edits)])]
    .filter((path) => edits[path] !== null)
    .sort();
  const open = files.includes(chosen) ? chosen : (files[0] ?? null);
  const stored = useMemo(() => {
    const data = open !== null && storedFiles.includes(open) ? readFile(bytes, open) : undefined;
    return data ? toContent(data as Uint8Array<ArrayBuffer>) : null;
  }, [bytes, open, storedFiles]);
  const content = (open === null ? null : edits[open]) ?? stored;
  const state = open === null || !name ? null : stateName(name, open);

  const edit = (path: string, value: string) =>
    onEdits(value === stored ? without(edits, path) : { ...edits, [path]: value });

  return (
    <Stack spacing={1}>
      <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
        {open !== null && (
          <Autocomplete
            disableClearable
            size="small"
            options={files}
            value={open}
            onChange={(_event, path) => setChosen(path)}
            sx={{ flex: '1 1 300px' }}
            renderInput={(params) => <TextField {...params} label={`File (${files.length})`} />}
          />
        )}
        {editable && (
          <>
            <Button size="small" onClick={() => setAdding(true)}>
              Add file
            </Button>
            <Button size="small" component="label">
              Upload files
              <input
                hidden
                multiple
                type="file"
                aria-label="Files to upload"
                onChange={(event) => {
                  setUploads([...(event.target.files ?? [])]);
                  // So that the same file can be chosen again.
                  event.target.value = '';
                }}
              />
            </Button>
            {open !== null && (
              <Button
                size="small"
                color="error"
                onClick={() =>
                  onEdits(
                    storedFiles.includes(open) ? { ...edits, [open]: null } : without(edits, open)
                  )
                }
              >
                Delete file
              </Button>
            )}
          </>
        )}
      </Stack>
      {open !== null && name && (
        <Typography variant="body2" sx={{ color: 'text.secondary', overflowWrap: 'anywhere' }}>
          {state ? (
            <>
              Apply this with{' '}
              <code>
                state.apply {state}
                {saltenv !== 'base' && ` saltenv=${saltenv}`}
              </code>
              .
            </>
          ) : (
            <>
              States can use this file as{' '}
              <code>
                salt://agartha_states/{name}/{open}
                {saltenv !== 'base' && `?saltenv=${saltenv}`}
              </code>
              .
            </>
          )}
        </Typography>
      )}
      {open !== null && typeof content === 'string' && (
        <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
          <Suspense fallback={<div>Loading editor…</div>}>
            {/* The key keeps Undo from restoring the text of another file. */}
            <PillarEditor
              key={open}
              value={content}
              minHeight="240px"
              plain={!/\.(sls|ya?ml|json)$/i.test(open)}
              readOnly={!editable}
              onChange={(value) => edit(open, value)}
            />
          </Suspense>
        </Box>
      )}
      {open !== null && content instanceof Uint8Array && (
        <Alert
          severity="info"
          action={
            <Button
              size="small"
              onClick={() => downloadBlob(new Blob([content]), open.split('/').at(-1)!)}
            >
              Download
            </Button>
          }
        >
          This file isn’t text, so it can’t be shown. It has {formatSize(content.length)}.
        </Alert>
      )}
      {Object.keys(edits).length > 0 && storedFiles.length > 0 && (
        <Alert severity="info">
          Not saved yet:
          {Object.entries(edits)
            .sort(([a], [b]) => a.localeCompare(b))
            .map(([path, value]) => (
              <Box key={path} sx={{ overflowWrap: 'anywhere' }}>
                {value === null ? 'Deleted' : storedFiles.includes(path) ? 'Changed' : 'Added'}{' '}
                {path}
                <Button
                  size="small"
                  aria-label={`Undo ${path}`}
                  onClick={() => onEdits(without(edits, path))}
                >
                  Undo
                </Button>
              </Box>
            ))}
        </Alert>
      )}
      {adding && (
        <AddFileDialog
          files={files}
          example="nginx.sls"
          onClose={() => setAdding(false)}
          onAdd={(path) => {
            // Adding back a deleted file restores it.
            onEdits(edits[path] === null ? without(edits, path) : { ...edits, [path]: '' });
            setChosen(path);
            setAdding(false);
          }}
        />
      )}
      {uploads.length > 0 && (
        <UploadDialog
          uploads={uploads}
          files={files}
          onClose={() => setUploads([])}
          onAdd={(added) => {
            onEdits({ ...edits, ...added });
            setChosen(Object.keys(added)[0]);
            setUploads([]);
          }}
        />
      )}
    </Stack>
  );
};

export default TreeFiles;
