import React, { lazy, Suspense, useState } from 'react';
import { Link, useParams, useLocation, useNavigate, useSearchParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';

import { useSavedJobs } from 'src/hooks/savedJobs/useSavedJobs.ts';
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
import { downloadBlob } from 'src/utils/downloadBlob.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import RunPlaybook from './RunPlaybook.tsx';
import ImportDialog from './ImportDialog.tsx';
import ProjectFiles from './ProjectFiles.tsx';
import SourceDialog from './SourceDialog.tsx';
import SourceStatus from './SourceStatus.tsx';
import { fromBase64 } from './projectFiles.ts';
import FreezeNotice from '../freezes/FreezeNotice.tsx';
import SharingFields from '../teams/SharingFields.tsx';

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

const FIELDS = ['name', 'description', 'shared', 'teams', 'content', 'archive', 'entry'] as const;

const inputOf = ({ archive, ...playbook }: PlaybookDetail): PlaybookInput => ({
  name: playbook.name,
  description: playbook.description,
  shared: playbook.shared,
  teams: playbook.teams,
  content: playbook.content,
  archive: archive ?? '',
  entry: playbook.entry,
  changes: {},
});

function download({ name, content, archive }: PlaybookInput) {
  const blob = archive
    ? new Blob([fromBase64(archive)], { type: 'application/zip' })
    : new Blob([content], { type: 'application/yaml' });
  const base = name.trim().replace(/[^\w.-]+/g, '-') || 'playbook';
  downloadBlob(blob, `${base}.${archive ? 'zip' : 'yml'}`);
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
      {versions.map(({ version, author, commit, created_at }) => (
        <MenuItem key={version} value={version}>
          {version} by {author}, {formatTime(created_at)}
          {commit && `, commit ${commit.slice(0, 7)}`}
        </MenuItem>
      ))}
    </TextField>
  );
};

/** Fills in the run form from the saved job that the address names. */
const RunSection: React.FC<{ playbook: PlaybookDetail; disabled: boolean }> = (props) => {
  const job = useSearchParams()[0].get('job');
  const { data: jobs, error } = useSavedJobs(job !== null);
  if (!job) return <RunPlaybook {...props} />;
  if (!jobs && !error) return <CircularProgress color="success" />;
  const saved = jobs?.find(
    (item) => String(item.id) === job && item.playbook?.playbook_id === props.playbook.id
  );
  return (
    <>
      {!saved && <Alert severity="warning">The saved job can’t be found.</Alert>}
      <RunPlaybook key={job} {...props} saved={saved} />
    </>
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
  const [following, setFollowing] = useState(false);
  const [fileError, setFileError] = useState('');
  const [project, setProject] = useState({
    files: (stored ?? initialProject)?.files ?? [],
    entries: (stored ?? initialProject)?.entries ?? [],
    warnings: [] as string[],
  });
  const savePlaybook = useSavePlaybook();
  const unpack = useImportPlaybook();
  const deletePlaybook = useDeletePlaybook();

  const editable = playbook?.editable ?? true;
  const source = playbook?.source;
  const contentEditable = editable && !source;
  const old = playbook !== undefined && playbook.content_version !== playbook.version;
  const filesChanged = Object.keys(draft.changes).length > 0;
  const dirty = filesChanged || FIELDS.some((field) => draft[field] !== saved[field]);
  const runnable =
    !filesChanged &&
    (['content', 'archive', 'entry'] as const).every((field) => draft[field] === saved[field]);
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
    update({
      content,
      archive: archive ?? '',
      entry,
      changes: {},
      ...(draft.name.trim() ? {} : { name }),
    });
  };

  const show = (result: PlaybookDetail) => {
    const input = inputOf(result);
    setProject({ files: result.files, entries: result.entries, warnings: [] });
    setPlaybook(result);
    setSaved(input);
    setDraft(input);
    navigate(`/playbook/${result.id}`, { replace: true });
  };
  const save = () => savePlaybook.mutate({ playbook, input: draft }, { onSuccess: show });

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
      <FreezeNotice />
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
        {playbook && source && (
          <SourceStatus
            id={playbook.id}
            source={source}
            editable={editable}
            // What isn't saved yet would get lost.
            disabled={dirty}
            onChange={() => setFollowing(true)}
            onDone={show}
          />
        )}
        {contentEditable && (
          <Stack direction="row" useFlexGap sx={{ mb: 1, gap: 1, flexWrap: 'wrap' }}>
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
            <Button
              size="small"
              disabled={playbook !== undefined && dirty}
              onClick={() => setFollowing(true)}
            >
              Follow a Git repository…
            </Button>
          </Stack>
        )}
        {project.warnings.map((warning) => (
          <Alert key={warning} severity="warning" sx={{ mb: 1 }}>
            {warning}
          </Alert>
        ))}
        {draft.archive ? (
          <ProjectFiles
            archive={draft.archive}
            files={project.files}
            entries={project.entries}
            entry={draft.entry}
            changes={draft.changes}
            editable={contentEditable}
            onEntry={(entry) => update({ entry })}
            onChanges={(changes) => update({ changes })}
          />
        ) : (
          <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
            <Suspense fallback={<div>Loading editor…</div>}>
              <PillarEditor
                value={draft.content}
                minHeight="240px"
                readOnly={!contentEditable}
                onChange={(content) => update({ content })}
              />
            </Suspense>
          </Box>
        )}
      </Box>
      <SharingFields
        value={draft}
        disabled={playbook?.manageable === false}
        label="Share with everyone: others can see and run it, but not change it"
        onChange={({ shared, teams }) => update({ shared, teams })}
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
              (old && Boolean(source)) ||
              (playbook !== undefined && !dirty && !old)
            }
            onClick={save}
          >
            {old ? 'Save as the latest version' : 'Save'}
          </Button>
        )}
        <Button disabled={filesChanged} onClick={() => download(draft)}>
          Download
        </Button>
        {playbook && (
          <Button
            component={Link}
            to="/playbook/new"
            state={{ ...draft, ...project, name: `${draft.name} copy` }}
          >
            Make a copy
          </Button>
        )}
        {playbook?.manageable && (
          <Button color="error" onClick={() => setDeleting(true)}>
            Delete
          </Button>
        )}
      </Stack>
      {playbook && <RunSection playbook={playbook} disabled={!runnable} />}

      {following && (
        <SourceDialog
          playbook={playbook}
          draft={draft}
          onSaved={(result) => {
            setFollowing(false);
            show(result);
          }}
          onClose={() => setFollowing(false)}
        />
      )}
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
            This removes all versions
            {playbook.shared || playbook.teams.length > 0 ? ' for everyone' : ''} and can’t be
            undone.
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
        teams: [],
        content: state?.content ?? EXAMPLE,
        archive: state?.archive ?? '',
        entry: state?.entry ?? '',
        changes: state?.changes ?? {},
      }}
      initialProject={state ?? undefined}
    />
  );
};

export default PlaybookView;
