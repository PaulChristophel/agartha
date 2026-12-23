import React, { useState } from 'react';
import { Link } from 'react-router-dom';

import Box from '@mui/material/Box';
import Tab from '@mui/material/Tab';
import Chip from '@mui/material/Chip';
import Tabs from '@mui/material/Tabs';
import Paper from '@mui/material/Paper';
import Table from '@mui/material/Table';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import useHighState from 'src/hooks/highState/useHighState.ts';
import useReturnPaginated from 'src/hooks/saltReturn/useReturnPaginated.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { isApiError } from 'src/api/client.ts';

import { STATUSES } from '../conformity/status.ts';
import { statesOf, statusOf } from '../conformityDetails/states.ts';

const EVER = '1970-01-01T00:00:00Z';

const Failure: React.FC<{ error: unknown }> = ({ error }) => (
  <Typography variant="body2" color="error">
    Couldn’t load: {errorMessage(error)}
  </Typography>
);

interface GrainData {
  fqdn?: string;
  os?: string;
  oscodename?: string;
  osrelease?: string;
  lastJob?: string;
  lastHighstate?: string;
  highstateConformity?: string;
  id?: string;
  master?: string;
  saltversion?: string;
  saltpath?: string;
  pythonversion?: string[];
  saltopts?: {
    master?: string;
    saltenv?: string;
    pillarenv?: string;
    master_port?: string;
    publish_port?: string;
  };
}

interface CommonDetailsProps {
  minion: string;
  grainData: GrainData | null; // Allow for null initially
}

const CommonDetails: React.FC<CommonDetailsProps> = ({ minion, grainData }) => {
  const [tabValue, setTabValue] = useState(0);
  const tabs = [
    { label: 'Common', key: 'common' },
    { label: 'Salt', key: 'salt' },
    ...(grainData?.saltopts ? [{ label: 'SaltOpts', key: 'saltopts' }] : []),
  ];

  const handleTabChange = (_event: React.SyntheticEvent, newValue: number) => {
    setTabValue(newValue);
  };

  // Loads the same as the HighState tab, so that they share one request.
  const highstate = useHighState(minion, true, true);
  // Without a start, the API only looks at the last 7 days.
  const { returns, isLoading, error } = useReturnPaginated({ minion, since: EVER }, 1, 1);

  if (!grainData) {
    return <CircularProgress color="success" />;
  }

  const [lastJob] = returns;
  const noHighstate = isApiError(highstate.error) && highstate.error.status === 404;

  const lastJobCell = () => {
    if (isLoading) return <CircularProgress size={20} />;
    if (error) return <Failure error={error} />;
    if (!lastJob) return 'None on record';
    return (
      <Link to={`/return/${lastJob.jid}/${encodeURIComponent(lastJob.id)}/`}>
        {formatTime(lastJob.alter_time)}
      </Link>
    );
  };

  const highstateCell = () => {
    if (highstate.isLoading) return <CircularProgress size={20} />;
    if (noHighstate) return 'None on record';
    if (highstate.error) return <Failure error={highstate.error} />;
    return (
      <Link to={`/conformity/${encodeURIComponent(minion)}/`}>
        {formatTime(highstate.alterTime)}
      </Link>
    );
  };

  const conformityCell = () => {
    if (highstate.isLoading) return <CircularProgress size={20} />;
    if (highstate.error && !noHighstate) return 'Unknown';
    const { label, color } =
      STATUSES[noHighstate ? 'no_highstate' : statusOf(statesOf(highstate.returnData))];
    return <Chip variant="outlined" label={label} color={color} />;
  };

  const renderTabContent = (key: string) => {
    const saltopts = grainData.saltopts ?? {};
    const data = (() => {
      switch (key) {
        case 'common':
          return [
            ['FQDN', grainData.fqdn ?? 'N/A'],
            [
              'OS',
              `${grainData.os ?? 'N/A'} ${grainData.osrelease ?? 'N/A'} (${grainData.oscodename ?? 'N/A'})`,
            ],
            ['Last Job', lastJobCell()],
            ['Last Highstate', highstateCell()],
            ['Highstate Conformity', conformityCell()],
          ];
        case 'salt':
          return [
            ['ID', grainData.id ?? 'N/A'],
            ['Master', grainData.master ?? 'N/A'],
            ['Version', grainData.saltversion ?? 'N/A'],
            ['Path', grainData.saltpath ?? 'N/A'],
            ['Python', grainData.pythonversion ? grainData.pythonversion.join('.') : 'N/A'],
          ];
        case 'saltopts':
          return [
            ['Master', saltopts.master ?? 'N/A'],
            ['Saltenv', saltopts.saltenv ?? 'N/A'],
            ['Pillarenv', saltopts.pillarenv ?? 'N/A'],
            ['Master Port', saltopts.master_port ?? 'N/A'],
            ['Publish Port', saltopts.publish_port ?? 'N/A'],
          ];
        default:
          return [];
      }
    })();

    return (
      <TableContainer component={Paper}>
        <Table size="small">
          <TableBody>
            {data.map(([label, value]) => (
              <TableRow key={label as string}>
                <TableCell align="left" sx={{ px: 1 }}>
                  {label}
                </TableCell>
                <TableCell align="right" sx={{ px: 1, overflowWrap: 'anywhere' }}>
                  {value}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
    );
  };

  return (
    <Box>
      <Typography variant="h6" gutterBottom>
        Common Details
      </Typography>
      <Paper sx={{ borderBottom: 1, borderColor: 'divider' }}>
        <Tabs variant="scrollable" value={tabValue} onChange={handleTabChange}>
          {tabs.map((tab) => (
            <Tab label={tab.label} key={tab.key} />
          ))}
        </Tabs>
      </Paper>
      <Box sx={{ padding: 0 }}>{renderTabContent(tabs[tabValue].key)}</Box>
    </Box>
  );
};

export default CommonDetails;
