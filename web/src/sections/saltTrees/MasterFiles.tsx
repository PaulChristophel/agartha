import { Link, useSearchParams } from 'react-router-dom';
import React, { lazy, useMemo, useState, Suspense } from 'react';

import Box from '@mui/material/Box';
import List from '@mui/material/List';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import Breadcrumbs from '@mui/material/Breadcrumbs';
import ListItemText from '@mui/material/ListItemText';
import ListItemButton from '@mui/material/ListItemButton';
import CircularProgress from '@mui/material/CircularProgress';

import type { TreeKind } from 'src/hooks/saltTrees/useSaltTrees.ts';
import { useMasterFile, useMasterRoots } from 'src/hooks/saltTrees/useMasterFiles.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { LABELS, filesOf, folderContents } from './trees.ts';

const PillarEditor = lazy(() => import('../run/PillarEditor.tsx'));

/** More rows would make the page slow. */
const MAX_ROWS = 300;

/** Shows a file as the Salt master has it. */
const MasterFile: React.FC<{ kind: TreeKind; saltenv: string; path: string }> = ({
  kind,
  saltenv,
  path,
}) => {
  const { data: copies, error } = useMasterFile(kind, saltenv, path);
  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
  if (!copies) return <CircularProgress color="success" />;
  if (copies.length === 0) {
    return (
      <Alert severity="info">
        Salt didn’t return this file. It isn’t text, doesn’t exist any more
        {kind === 'states'
          ? ', or is a symbolic link that leads out of its folder in file_roots. Salt doesn’t read such links for this page, but minions can still get the file.'
          : '.'}
      </Alert>
    );
  }
  return (
    <Stack spacing={2}>
      {copies.map((copy, index) => (
        <Box key={copy.path}>
          {index === 1 && (
            <Alert severity="warning" sx={{ mb: 1 }}>
              Salt doesn’t use what follows, because it finds the file above first.
            </Alert>
          )}
          <Typography variant="body2" sx={{ color: 'text.secondary', overflowWrap: 'anywhere' }}>
            {copy.path}
          </Typography>
          <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
            <Suspense fallback={<div>Loading editor…</div>}>
              <PillarEditor
                readOnly
                value={copy.content}
                plain={!/\.(sls|ya?ml|json)$/i.test(path)}
                onChange={() => undefined}
              />
            </Suspense>
          </Box>
        </Box>
      ))}
    </Stack>
  );
};

/** Lets people look through the file_roots or pillar_roots. The address keeps the place. */
const MasterFiles: React.FC<{ kind: TreeKind }> = ({ kind }) => {
  const { data: roots, error, isFetching, refetch } = useMasterRoots(kind);
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState('');

  const saltenvs = useMemo(() => [...new Set(roots?.map(({ saltenv }) => saltenv))], [roots]);
  const saltenv =
    params.get('saltenv') ?? (saltenvs.includes('base') ? 'base' : (saltenvs[0] ?? 'base'));
  const files = useMemo(() => filesOf(roots ?? [], saltenv), [roots, saltenv]);
  const file = params.get('file');
  const folder = file ? file.slice(0, file.lastIndexOf('/') + 1) : (params.get('folder') ?? '');

  const to = (place: Record<string, string>) =>
    `?${new URLSearchParams({ saltenv, ...place }).toString()}`;

  const wanted = search.trim().toLowerCase();
  const found = useMemo(
    () => (wanted ? files.filter((path) => path.toLowerCase().includes(wanted)) : []),
    [files, wanted]
  );
  const contents = useMemo(() => folderContents(files, folder), [files, folder]);
  const rows = wanted
    ? found.map((path) => ({ key: path, label: path, to: to({ file: path }), path }))
    : [
        ...contents.folders.map((name) => ({
          key: `${name}/`,
          label: `${name}/`,
          to: to({ folder: `${folder}${name}/` }),
          path: null,
        })),
        ...contents.files.map((name) => ({
          key: name,
          label: name,
          to: to({ file: folder + name }),
          path: folder + name,
        })),
      ];

  if (error && !roots) {
    return (
      <Alert severity="error" action={<Button onClick={() => void refetch()}>Try again</Button>}>
        {errorMessage(error)}
      </Alert>
    );
  }
  if (!roots) return <CircularProgress color="success" />;

  const parts = folder.split('/').filter(Boolean);
  return (
    <Stack spacing={2}>
      <Typography variant="body2" sx={{ color: 'text.secondary', overflowWrap: 'anywhere' }}>
        {roots.some((root) => root.saltenv === saltenv)
          ? `From ${roots
              .filter((root) => root.saltenv === saltenv)
              .map(({ path }) => path)
              .join(', ')} on the Salt master.`
          : `The Salt master has no ${LABELS[kind].roots} for ${saltenv}.`}{' '}
        What it gets in other ways, such as from Git, and folders behind symbolic links aren’t
        listed.
      </Typography>
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
        {saltenvs.length > 1 && (
          <TextField
            select
            size="small"
            label="Environment"
            value={saltenvs.includes(saltenv) ? saltenv : ''}
            onChange={(event) => setParams({ saltenv: event.target.value })}
            sx={{ minWidth: 160 }}
          >
            {saltenvs.map((name) => (
              <MenuItem key={name} value={name}>
                {name}
              </MenuItem>
            ))}
          </TextField>
        )}
        <TextField
          size="small"
          label="Find files"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          sx={{ flex: '1 1 240px' }}
        />
        <Button disabled={isFetching} onClick={() => void refetch()}>
          Refresh
        </Button>
      </Stack>
      <Box
        sx={{
          display: 'grid',
          gap: 2,
          alignItems: 'start',
          gridTemplateColumns: { xs: 'minmax(0, 1fr)', md: 'minmax(0, 1fr) minmax(0, 2fr)' },
        }}
      >
        <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1 }}>
          {wanted ? (
            <Typography variant="body2" sx={{ px: 1 }}>
              {found.length === 1 ? '1 file' : `${found.length} files`}
            </Typography>
          ) : (
            <Breadcrumbs aria-label="Folder" sx={{ px: 1 }}>
              <Link to={to({})}>{saltenv}</Link>
              {parts.map((part, index) => (
                <Link
                  key={`${index} ${part}`}
                  to={to({ folder: `${parts.slice(0, index + 1).join('/')}/` })}
                >
                  {part}
                </Link>
              ))}
            </Breadcrumbs>
          )}
          <List dense aria-label="Files" sx={{ maxHeight: '60vh', overflow: 'auto' }}>
            {rows.slice(0, MAX_ROWS).map((row) => (
              <ListItemButton
                key={row.key}
                component={Link}
                to={row.to}
                selected={row.path !== null && row.path === file}
              >
                <ListItemText primary={row.label} sx={{ overflowWrap: 'anywhere' }} />
              </ListItemButton>
            ))}
          </List>
          {rows.length > MAX_ROWS && (
            <Typography variant="body2" sx={{ px: 1, color: 'text.secondary' }}>
              {rows.length - MAX_ROWS} more aren’t shown. Use Find files to narrow them down.
            </Typography>
          )}
          {rows.length === 0 && !wanted && (
            <Typography variant="body2" sx={{ px: 1, color: 'text.secondary' }}>
              There are no files here.
            </Typography>
          )}
        </Box>
        {file ? (
          <MasterFile key={`${saltenv} ${file}`} kind={kind} saltenv={saltenv} path={file} />
        ) : (
          <Typography sx={{ color: 'text.secondary' }}>Choose a file to read it.</Typography>
        )}
      </Box>
    </Stack>
  );
};

export default MasterFiles;
