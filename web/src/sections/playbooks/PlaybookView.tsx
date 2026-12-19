import React, { lazy, Suspense, useState } from 'react';
import { Link, useParams, useLocation, useNavigate, useSearchParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Checkbox from '@mui/material/Checkbox';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';
import FormControlLabel from '@mui/material/FormControlLabel';

import {
  usePlaybook,
  useSavePlaybook,
  useDeletePlaybook,
  useImportPlaybook,
  type PlaybookInput,
  usePlaybookVersions,
  type PlaybookDetail,
  type ImportedPlaybook,
} from 'src/hooks/playbooks/usePlaybooks.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import RunPlaybook from './RunPlaybook.tsx';
import ImportDialog from './ImportDialog.tsx';

const PillarEditor = lazy(() => import('../run/PillarEditor.tsx'));

const EXAMPLE = `- name: Example
  hosts: all
  tasks:
    - name: Say hello
      ansible.builtin.debug:
        msg: Hello from {{ ansible_facts.hostname }}
`;

const toBase64 = async (file: Blob) =>
  new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).replace(/^[^,]*,?/, ''));
    reader.onerror = () => reject(reader.error ?? new Error('The file can’t be read.'));
    reader.readAsDataURL(file);
  });

const FIELDS = ['name', 'description', 'shared', 'content', 'archive', 'entry'] as const;

const inputOf = ({ archive, ...playbook }: PlaybookDetail): PlaybookInput => ({
  name: playbook.name,
  description: playbook.description,
  shared: playbook.shared,
  content: playbook.content,
  archive: archive ?? '',
  entry: playbook.entry,
});

function download({ name, content, archive }: PlaybookInput) {
  const blob = archive
    ? new Blob([Uint8Array.from(atob(archive), (char) => char.charCodeAt(0))], {
        type: 'application/zip',
      })
    : new Blob([content], { type: 'application/yaml' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = `${name.trim().replace(/[^\w.-]+/g, '-') || 'playbook'}.${archive ? 'zip' : 'yml'}`;
  link.click();
  URL.revokeObjectURL(url);
}

const VersionSelect: React.FC<{ playbook: PlaybookDetail }> = ({ playbook }) => {
  const { data: versions = [] } = usePlaybookVersions(playbook.id);
  const [, setParams] = useSearchParams();
  const value = versions.length > 0 ? playbook.content_version : '';
  return (
    <TextField
      select
      size="small"
      label="Version"
      value={value}
      onChange={(event) => {
        const version = Number(event.target.value);
        setParams(version === playbook.version ? {} : { version: String(version) });
      }}
      sx={{ minWidth: 280 }}
    >
      {versions.map(({ version, author, created_at }) => (
        <MenuItem key={version} value={version}>
          {version} by {author}, {formatTime(created_at)}
        </MenuItem>
      ))}
    </TextField>
  );
};

const PlaybookEditor: React.FC<{
  stored?: PlaybookDetail;
  initial: PlaybookInput;
  initialProject?: { files: string[]; entries: string[] };
}> = ({ stored, initial, initialProject }) => {
  const navigate = useNavigate();
  // Only saving moves this on, so that a save fails if someone else stored a newer version.
  const [playbook, setPlaybook] = useState(stored);
  const [saved, setSaved] = useState(initial);
  const [draft, setDraft] = useState(initial);
  const [importing, setImporting] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [fileError, setFileError] = useState('');
  const [project, setProject] = useState({
    files: (stored ?? initialProject)?.files ?? [],
    entries: (stored ?? initialProject)?.entries ?? [],
    warnings: [] as string[],
  });
  // The server sends only the contents of the playbook that was chosen last.
  const [shownEntry, setShownEntry] = useState(initial.entry);
  const savePlaybook = useSavePlaybook();
  const unpack = useImportPlaybook();
  const deletePlaybook = useDeletePlaybook();

  const editable = playbook?.editable ?? true;
  const old = playbook !== undefined && playbook.content_version !== playbook.version;
  const dirty = FIELDS.some((field) => draft[field] !== saved[field]);
  const runnable = (['content', 'archive', 'entry'] as const).every(
    (field) => draft[field] === saved[field]
  );
  const update = (change: Partial<PlaybookInput>) => {
    savePlaybook.reset();
    setDraft((current) => ({ ...current, ...change }));
  };
  const load = ({ name, content, archive, entry, ...imported }: ImportedPlaybook) => {
    setProject({
      files: imported.files ?? [],
      entries: imported.entries ?? [],
      warnings: imported.warnings ?? [],
    });
    setShownEntry(entry);
    update({ content, archive: archive ?? '', entry, ...(draft.name.trim() ? {} : { name }) });
  };

  const save = () =>
    savePlaybook.mutate(
      { playbook, input: draft },
      {
        onSuccess: (result) => {
          const input = inputOf(result);
          setProject({ files: result.files, entries: result.entries, warnings: [] });
          setPlaybook(result);
          setShownEntry(input.entry);
          setSaved(input);
          setDraft(input);
          navigate(`/playbook/${result.id}`, { replace: true });
        },
      }
    );

  const upload = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const input = event.target;
    const file = input.files?.[0];
    if (!file) return;
    setFileError('');
    try {
      const name = file.name.replace(/\.(ya?ml|zip)$/i, '');
      if (/\.zip$/i.test(file.name)) {
        load({ ...(await unpack.mutateAsync({ archive: await toBase64(file) })), name });
      } else {
        load({
          name,
          content: await file.text(),
          archive: '',
          entry: '',
          files: [],
          entries: [],
          warnings: [],
        });
      }
    } catch (error) {
      setFileError(errorMessage(error));
    }
    input.value = '';
  };

  return (
    <Stack spacing={3}>
      <Stack
        direction="row"
        useFlexGap
        sx={{ justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 1 }}
      >
        <Box>
          <Link to="/playbooks">All playbooks</Link>
          <Typography variant="h4" sx={{ overflowWrap: 'anywhere' }}>
            {playbook ? saved.name : 'New playbook'}
          </Typography>
          {playbook && (
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              Owned by {playbook.owner}
            </Typography>
          )}
        </Box>
        {playbook && <VersionSelect playbook={playbook} />}
      </Stack>
      {old && (
        <Alert severity="info">
          This is version {playbook.content_version}. The latest is version {playbook.version}.
        </Alert>
      )}
      <TextField
        required
        label="Name"
        value={draft.name}
        disabled={!editable}
        onChange={(event) => update({ name: event.target.value })}
        slotProps={{ htmlInput: { maxLength: 255 } }}
      />
      <TextField
        multiline
        label="Description"
        value={draft.description}
        disabled={!editable}
        onChange={(event) => update({ description: event.target.value })}
      />
      <Box>
        {editable && (
          <Stack direction="row" spacing={1} sx={{ mb: 1 }}>
            <Button size="small" component="label">
              Upload playbook or zip
              <input
                hidden
                type="file"
                accept=".yml,.yaml,.zip"
                aria-label="Playbook file"
                onChange={(event) => void upload(event)}
              />
            </Button>
            <Button size="small" onClick={() => setImporting(true)}>
              Import from Git
            </Button>
          </Stack>
        )}
        {draft.archive && (
          <Stack spacing={1} sx={{ mb: 1 }}>
            <TextField
              select
              size="small"
              label="Playbook to run"
              value={draft.entry}
              disabled={!editable}
              onChange={(event) => update({ entry: event.target.value })}
            >
              {project.entries.map((entry) => (
                <MenuItem key={entry} value={entry}>
                  {entry}
                </MenuItem>
              ))}
            </TextField>
            <details>
              <summary>Files in this project: {project.files.length}</summary>
              <Box
                component="ul"
                sx={{ m: 0, maxHeight: 240, overflow: 'auto', fontFamily: 'monospace' }}
              >
                {project.files.map((file) => (
                  <li key={file}>{file}</li>
                ))}
              </Box>
            </details>
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              To change files in a project, upload or import it again.
            </Typography>
          </Stack>
        )}
        {project.warnings.map((warning) => (
          <Alert key={warning} severity="warning" sx={{ mb: 1 }}>
            {warning}
          </Alert>
        ))}
        {draft.archive && draft.entry !== shownEntry ? (
          <Typography variant="body2">Save to see this playbook.</Typography>
        ) : (
          <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
            <Suspense fallback={<div>Loading editor…</div>}>
              <PillarEditor
                value={draft.content}
                minHeight="240px"
                readOnly={!editable || draft.archive !== ''}
                onChange={(content) => update({ content })}
              />
            </Suspense>
          </Box>
        )}
      </Box>
      <FormControlLabel
        control={
          <Checkbox
            checked={draft.shared}
            disabled={!editable}
            onChange={(event) => update({ shared: event.target.checked })}
          />
        }
        label="Share with everyone: others can see and run it, but only you and superusers can change it"
      />
      {fileError && <Alert severity="error">{fileError}</Alert>}
      {savePlaybook.error && <Alert severity="error">{errorMessage(savePlaybook.error)}</Alert>}
      <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', gap: 1 }}>
        {editable && (
          <Button
            variant="contained"
            disabled={
              !draft.name.trim() ||
              !draft.content.trim() ||
              savePlaybook.isPending ||
              (playbook !== undefined && !dirty && !old)
            }
            onClick={save}
          >
            {old ? 'Save as the latest version' : 'Save'}
          </Button>
        )}
        <Button onClick={() => download(draft)}>Download</Button>
        {playbook && (
          <Button
            component={Link}
            to="/playbook/new"
            state={{ ...draft, ...project, name: `${draft.name} copy` }}
          >
            Make a copy
          </Button>
        )}
        {playbook && editable && (
          <Button color="error" onClick={() => setDeleting(true)}>
            Delete
          </Button>
        )}
      </Stack>
      {playbook && <RunPlaybook playbook={playbook} disabled={!runnable} />}

      {importing && <ImportDialog onImport={load} onClose={() => setImporting(false)} />}
      {playbook && deleting && (
        <ConfirmDialog
          title={`Delete ${saved.name}?`}
          action="Delete"
          color="error"
          disabled={deletePlaybook.isPending}
          onClose={() => {
            deletePlaybook.reset();
            setDeleting(false);
          }}
          onConfirm={() =>
            deletePlaybook.mutate(playbook.id, { onSuccess: () => navigate('/playbooks') })
          }
        >
          <Typography>
            This removes all versions{playbook.shared ? ' for everyone' : ''} and can’t be undone.
          </Typography>
          {deletePlaybook.error && (
            <Alert severity="error">{errorMessage(deletePlaybook.error)}</Alert>
          )}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

const StoredPlaybook: React.FC<{ id: string }> = ({ id }) => {
  const [params] = useSearchParams();
  const version = params.get('version');
  const { data, error } = usePlaybook(id, version);
  if (error && !data) return <Alert severity="error">{errorMessage(error)}</Alert>;
  if (!data) return <CircularProgress color="success" />;
  return <PlaybookEditor key={version} stored={data} initial={inputOf(data)} />;
};

const PlaybookView: React.FC = () => {
  const { id = 'new' } = useParams();
  const { state } = useLocation() as {
    state: (Partial<PlaybookInput> & { files: string[]; entries: string[] }) | null;
  };
  if (id !== 'new') return <StoredPlaybook key={id} id={id} />;
  return (
    <PlaybookEditor
      key="new"
      initial={{
        name: state?.name ?? '',
        description: state?.description ?? '',
        shared: false,
        content: state?.content ?? EXAMPLE,
        archive: state?.archive ?? '',
        entry: state?.entry ?? '',
      }}
      initialProject={state ?? undefined}
    />
  );
};

export default PlaybookView;
