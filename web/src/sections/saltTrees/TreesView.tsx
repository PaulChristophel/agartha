import React, { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';

import Tab from '@mui/material/Tab';
import Chip from '@mui/material/Chip';
import Tabs from '@mui/material/Tabs';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import { useSaltTrees, type TreeKind } from 'src/hooks/saltTrees/useSaltTrees.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import HelpLink from 'src/components/HelpLink.tsx';

import { LABELS } from './trees.ts';
import MasterFiles from './MasterFiles.tsx';
import { describeTargets } from './targets.ts';
import SharingChips from '../teams/SharingChips.tsx';

/** Lists what users wrote in Agartha. */
const WrittenTrees: React.FC<{ kind: TreeKind }> = ({ kind }) => {
  const { data: trees = [], error, isPending } = useSaltTrees(kind);
  const [search, setSearch] = useState('');

  const wanted = search.trim().toLowerCase();
  const rows = trees.filter(({ name, description, owner }) =>
    [name, description, owner].some((text) => text.toLowerCase().includes(wanted))
  );

  return (
    <Stack spacing={2}>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        {kind === 'states'
          ? 'Write states here, with the files that they use, and apply them as agartha_states.NAME.'
          : 'Write pillar here for the minions that you choose. They get it under agartha_pillar:NAME.'}{' '}
        <HelpLink to="states-and-pillar#write-your-own">How it works</HelpLink>
      </Typography>
      <TextField
        size="small"
        label="Search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      {isPending && <CircularProgress color="success" />}
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {!isPending && !error && rows.length === 0 && (
        <Typography sx={{ color: 'text.secondary' }}>
          {trees.length > 0 ? 'Nothing matches.' : `No ${LABELS[kind].one} in Agartha yet.`}
        </Typography>
      )}
      {rows.length > 0 && (
        <TableContainer component={Paper}>
          <Table size="small" aria-label={`${LABELS[kind].title} in Agartha`}>
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Environment</TableCell>
                <TableCell>{kind === 'states' ? 'Highstate of' : 'Minions'}</TableCell>
                <TableCell>Owner</TableCell>
                <TableCell>Version</TableCell>
                <TableCell>Last changed</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {rows.map((tree) => (
                <TableRow key={tree.id}>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>
                    <Link to={`/${kind}/${tree.id}`}>{tree.name}</Link>
                    {!tree.served && (
                      <Chip
                        size="small"
                        variant="outlined"
                        label="Not offered"
                        title="The Salt master doesn’t get this."
                        sx={{ ml: 1 }}
                      />
                    )}
                    {tree.description && (
                      <Typography
                        variant="body2"
                        sx={{ color: 'text.secondary', whiteSpace: 'pre-line' }}
                      >
                        {tree.description}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell>{tree.saltenv}</TableCell>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>
                    {describeTargets(tree) || 'None'}
                  </TableCell>
                  <TableCell>
                    {tree.owner}
                    <SharingChips shared={tree.shared} teams={tree.teams} />
                  </TableCell>
                  <TableCell>{tree.version}</TableCell>
                  <TableCell>{formatTime(tree.updated_at)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
    </Stack>
  );
};

/** Shows the states or pillar of the Salt master, and those that users write in Agartha. */
const TreesView: React.FC<{ kind: TreeKind }> = ({ kind }) => {
  const [params, setParams] = useSearchParams();
  const tab = params.get('tab') === 'agartha' ? 'agartha' : 'master';
  return (
    <Stack spacing={2}>
      <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4">{LABELS[kind].title}</Typography>
        <Button variant="contained" component={Link} to={`/${kind}/new`}>
          New {LABELS[kind].one}
        </Button>
      </Stack>
      <Tabs
        value={tab}
        onChange={(_event, value: string) => setParams(value === 'agartha' ? { tab: value } : {})}
      >
        <Tab value="master" label="On the Salt master" />
        <Tab value="agartha" label="Written in Agartha" />
      </Tabs>
      {tab === 'master' ? <MasterFiles kind={kind} /> : <WrittenTrees kind={kind} />}
    </Stack>
  );
};

export default TreesView;
