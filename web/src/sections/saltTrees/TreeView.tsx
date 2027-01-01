import React, { lazy, useState, Suspense } from 'react';
import { Link, useParams, useLocation, useNavigate, useSearchParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Switch from '@mui/material/Switch';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import Autocomplete from '@mui/material/Autocomplete';
import CircularProgress from '@mui/material/CircularProgress';
import FormControlLabel from '@mui/material/FormControlLabel';

import {
  useSaltTree,
  type TreeKind,
  useSaveSaltTree,
  useDeleteSaltTree,
  useSaltTreeVersions,
  type SaltTreeDetail,
} from 'src/hooks/saltTrees/useSaltTrees.ts';

import formatTime from 'src/utils/formatTime.ts';
import { downloadBlob } from 'src/utils/downloadBlob.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import HelpLink from 'src/components/HelpLink.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import TreeFiles from './TreeFiles.tsx';
import SharingFields from '../teams/SharingFields.tsx';
import type { Sharing } from '../../hooks/teams/useTeams.ts';
import { readText, fromBase64 } from '../playbooks/projectFiles.ts';
import {
  LABELS,
  applyPath,
  copyFiles,
  toRequest,
  type Edits,
  nameProblem,
  PILLAR_FILE,
  saltenvProblem,
} from './trees.ts';

const PillarEditor = lazy(() => import('../run/PillarEditor.tsx'));

const EXAMPLES: Record<TreeKind, string> = {
  states: `# With {{ tpldir }}, states find files next to this one.
/etc/motd:
  file.managed:
    - contents: Managed with Agartha
`,
  pillar: `port: 8080
`,
};

interface Draft extends Sharing {
  name: string;
  saltenv: string;
  description: string;
  served: boolean;
  minions: string[];
  edits: Edits;
}

const FIELDS = ['description', 'served', 'shared', 'teams', 'minions'] as const;

const draftOf = (tree: SaltTreeDetail): Draft => ({
  name: tree.name,
  saltenv: tree.saltenv,
  description: tree.description,
  served: tree.served,
  shared: tree.shared,
  teams: tree.teams,
  minions: tree.minions,
  edits: {},
});

const VersionSelect: React.FC<{ tree: SaltTreeDetail }> = ({ tree }) => {
  const { data: versions = [] } = useSaltTreeVersions(tree.id);
  const [, setParams] = useSearchParams();
  return (
    <TextField
      select
      size="small"
      label="Version"
      value={versions.length > 0 ? tree.content_version : ''}
      onChange={(event) => {
        const version = Number(event.target.value);
        setParams(version === tree.version ? {} : { version: String(version) });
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

const PillarFile: React.FC<{
  archive: string;
  edits: Edits;
  editable: boolean;
  onEdits: (edits: Edits) => void;
}> = ({ archive, edits, editable, onEdits }) => {
  const stored = archive ? readText(fromBase64(archive), PILLAR_FILE) : null;
  const edited = edits[PILLAR_FILE];
  return (
    <Box>
      <Alert severity="info" sx={{ mb: 1 }}>
        Write plain YAML, without templates. Whoever can see this page can read it, so keep
        passwords in <Link to="/credentials">credentials</Link>.
      </Alert>
      <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
        <Suspense fallback={<div>Loading editor…</div>}>
          <PillarEditor
            value={typeof edited === 'string' ? edited : (stored ?? '')}
            minHeight="240px"
            readOnly={!editable}
            onChange={(value) => onEdits(value === stored ? {} : { [PILLAR_FILE]: value })}
          />
        </Suspense>
      </Box>
    </Box>
  );
};

const TreeEditor: React.FC<{ kind: TreeKind; stored?: SaltTreeDetail; initial: Draft }> = ({
  kind,
  stored,
  initial,
}) => {
  const navigate = useNavigate();
  // Only saving moves this on, so that a save fails if someone else stored a newer version.
  const [tree, setTree] = useState(stored);
  const [saved, setSaved] = useState(initial);
  const [draft, setDraft] = useState(initial);
  const [deleting, setDeleting] = useState(false);
  const saveTree = useSaveSaltTree();
  const deleteTree = useDeleteSaltTree();

  const { title, one } = LABELS[kind];
  const editable = tree?.editable ?? true;
  const old = tree !== undefined && tree.content_version !== tree.version;
  const filesChanged = Object.keys(draft.edits).length > 0;
  const dirty = filesChanged || FIELDS.some((field) => draft[field] !== saved[field]);
  const problem = tree ? '' : nameProblem(draft.name) || saltenvProblem(draft.saltenv);
  const key = kind === 'states' ? 'agartha_states.' : 'agartha_pillar:';
  const update = (change: Partial<Draft>) => {
    saveTree.reset();
    setDraft((current) => ({ ...current, ...change }));
  };

  const save = () => {
    const { edits, ...input } = draft;
    saveTree.mutate(
      { tree, input: { ...input, kind, ...toRequest(edits) } },
      {
        onSuccess: (result) => {
          setTree(result);
          setSaved(draftOf(result));
          setDraft(draftOf(result));
          navigate(`/${kind}/${result.id}`, { replace: true });
        },
      }
    );
  };

  return (
    <Stack spacing={3}>
      <Stack
        direction="row"
        useFlexGap
        sx={{ justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 1 }}
      >
        <Box>
          <Link to={`/${kind}?tab=agartha`}>All {one} in Agartha</Link>
          <Typography variant="h4" sx={{ overflowWrap: 'anywhere' }}>
            {tree ? `${title}: ${tree.name}` : `New ${one}`}
          </Typography>
          {tree && (
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              Owned by {tree.owner}
              {kind === 'states' && `, in the environment ${tree.saltenv}`}
            </Typography>
          )}
        </Box>
        {tree && <VersionSelect tree={tree} />}
      </Stack>
      {old && (
        <Alert severity="info">
          This is version {tree.content_version}. The latest is version {tree.version}
          {tree.served && ', which is the one that Salt gets'}.
        </Alert>
      )}
      {!tree && (
        <TextField
          required
          label="Name"
          value={draft.name}
          error={draft.name !== '' && nameProblem(draft.name) !== ''}
          helperText={
            (draft.name && nameProblem(draft.name)) ||
            `Salt knows it as ${key}${draft.name || 'NAME'}. The name can’t be changed later.`
          }
          onChange={(event) => update({ name: event.target.value })}
        />
      )}
      {!tree && kind === 'states' && (
        <TextField
          required
          label="Environment"
          value={draft.saltenv}
          error={draft.saltenv !== '' && saltenvProblem(draft.saltenv) !== ''}
          helperText={
            (draft.saltenv && saltenvProblem(draft.saltenv)) ||
            'The saltenv of Salt, such as base, dev or prod. Each can have states with the same name. It can’t be changed later.'
          }
          onChange={(event) => update({ saltenv: event.target.value })}
        />
      )}
      <TextField
        multiline
        label="Description"
        value={draft.description}
        disabled={!editable}
        onChange={(event) => update({ description: event.target.value })}
      />
      <Autocomplete
        multiple
        freeSolo
        // Leaving the field keeps what was typed.
        autoSelect
        options={[]}
        value={draft.minions}
        disabled={!editable}
        onChange={(_event, minions) =>
          update({ minions: minions.map((minion) => minion.trim()).filter(Boolean) })
        }
        renderInput={(params) => (
          <TextField
            {...params}
            label={kind === 'states' ? 'Part of the highstate of' : 'Minions'}
            helperText={`IDs of minions, or patterns such as web*. Press Enter after each.${
              kind === 'states'
                ? ' Leave this empty to only apply the states by hand or from a top file.'
                : ''
            }`}
          />
        )}
      />
      {kind === 'states' ? (
        <TreeFiles
          name={tree?.name ?? (problem ? '' : draft.name)}
          saltenv={draft.saltenv}
          archive={tree?.archive ?? ''}
          files={tree?.files ?? []}
          edits={draft.edits}
          editable={editable}
          onEdits={(edits) => update({ edits })}
        />
      ) : (
        <PillarFile
          archive={tree?.archive ?? ''}
          edits={draft.edits}
          editable={editable}
          onEdits={(edits) => update({ edits })}
        />
      )}
      <Box>
        <FormControlLabel
          control={
            <Switch
              checked={draft.served}
              disabled={!editable}
              onChange={(event) => update({ served: event.target.checked })}
            />
          }
          label="Offer to the Salt master"
        />
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          {kind === 'states'
            ? `All minions can then read these files, and get the states where someone applies ${key}${draft.name || 'NAME'}. ${
                draft.minions.length > 0
                  ? `Each highstate of ${draft.minions.join(', ')} applies them too, also scheduled ones.`
                  : 'Saving changes what they get.'
              }`
            : `The chosen minions then get this under ${key}${draft.name || 'NAME'}, as soon as their pillar is refreshed.`}{' '}
          <HelpLink to="states-and-pillar#write-your-own">
            The master must be set up for it.
          </HelpLink>
        </Typography>
      </Box>
      <SharingFields
        value={draft}
        disabled={tree?.manageable === false}
        label="Share with everyone: others can see it, but not change it"
        onChange={({ shared, teams }) => update({ shared, teams })}
      />
      {saveTree.error && <Alert severity="error">{errorMessage(saveTree.error)}</Alert>}
      <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', gap: 1 }}>
        {editable && (
          <Button
            variant="contained"
            disabled={
              problem !== '' || saveTree.isPending || (tree !== undefined && !dirty && !old)
            }
            onClick={save}
          >
            {old ? 'Save as the latest version' : 'Save'}
          </Button>
        )}
        {tree && kind === 'states' && tree.served && (
          <Button
            component={Link}
            to={applyPath(key + tree.name, tree.saltenv)}
            disabled={dirty || old}
          >
            Apply to minions…
          </Button>
        )}
        {tree && (
          <Button
            disabled={filesChanged}
            onClick={() =>
              downloadBlob(
                new Blob([fromBase64(tree.archive)], { type: 'application/zip' }),
                `${tree.name}.zip`
              )
            }
          >
            Download
          </Button>
        )}
        {tree && (
          <Button
            disabled={dirty}
            onClick={() => navigate(`/${kind}/new`, { state: { copyOf: tree } })}
          >
            {kind === 'states' ? 'Copy to another environment' : 'Make a copy'}
          </Button>
        )}
        {tree?.manageable && (
          <Button color="error" onClick={() => setDeleting(true)}>
            Delete
          </Button>
        )}
      </Stack>

      {tree && deleting && (
        <ConfirmDialog
          title={`Delete ${tree.name}?`}
          action="Delete"
          color="error"
          disabled={deleteTree.isPending}
          onClose={() => {
            deleteTree.reset();
            setDeleting(false);
          }}
          onConfirm={() =>
            deleteTree.mutate(tree, { onSuccess: () => navigate(`/${kind}?tab=agartha`) })
          }
        >
          <Typography>
            This removes all versions and can’t be undone.
            {tree.served &&
              (kind === 'states'
                ? ` Whatever still uses ${key}${tree.name} in Salt will fail.`
                : ' The minions lose this pillar.')}
          </Typography>
          {deleteTree.error && <Alert severity="error">{errorMessage(deleteTree.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

const StoredTree: React.FC<{ kind: TreeKind; id: string }> = ({ kind, id }) => {
  const version = useSearchParams()[0].get('version');
  const { data, error } = useSaltTree(id, version);
  if (error && !data) return <Alert severity="error">{errorMessage(error)}</Alert>;
  if (!data) return <CircularProgress color="success" />;
  if (data.kind !== kind) return <Alert severity="error">This address is wrong.</Alert>;
  return <TreeEditor key={version} kind={kind} stored={data} initial={draftOf(data)} />;
};

/** Shows states or pillar that were written in Agartha, or a form for new ones. */
const TreeView: React.FC<{ kind: TreeKind }> = ({ kind }) => {
  const { id = 'new' } = useParams();
  const { state } = useLocation() as { state: { copyOf?: SaltTreeDetail } | null };
  const source = state?.copyOf;
  if (id !== 'new') return <StoredTree key={id} kind={kind} id={id} />;
  return (
    <TreeEditor
      key="new"
      kind={kind}
      initial={{
        // States keep their name in another environment. Pillar needs another name.
        name: source && kind === 'states' ? source.name : '',
        saltenv: source && kind === 'states' ? '' : 'base',
        description: source?.description ?? '',
        served: false,
        shared: false,
        teams: [],
        minions: [],
        edits: source ? copyFiles(fromBase64(source.archive)) : { [PILLAR_FILE]: EXAMPLES[kind] },
      }}
    />
  );
};

export default TreeView;
