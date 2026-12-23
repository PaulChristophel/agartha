import React, { useState, useEffect } from 'react';
import { Link, useParams, useNavigate, useLocation } from 'react-router-dom';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Accordion from '@mui/material/Accordion';
import Typography from '@mui/material/Typography';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import CircularProgress from '@mui/material/CircularProgress';
import AccordionSummary from '@mui/material/AccordionSummary';
import AccordionDetails from '@mui/material/AccordionDetails';

import useHighState from 'src/hooks/highState/useHighState.ts';
import useConformity from 'src/hooks/conformity/useConformity.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';
import { isDict, formatState, formatMinion } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

interface ConformityDetailsPageParams extends Record<string, string | undefined> {
  id: string;
}

// type update
interface ReturnData {
  result: boolean;
  changes?: Record<string, unknown>;
  __run_num__?: number;
  __id__?: string;
  __sls__?: string;
  name?: string;
  comment?: string;
  duration?: number;
  start_time?: string;
}

const ConformityDetailsPage: React.FC = () => {
  const { id } = useParams<ConformityDetailsPageParams>();
  const navigate = useNavigate();
  const location = useLocation();
  const query = new URLSearchParams(location.search);
  const filterFromUrl = query.get('filter');

  const { alterTime, fun, returnId, returnJid, returnData, success, isLoading, error } =
    useHighState(id || '', true, false);
  const { trueCount, falseCount, changedCount, unchangedCount } = useConformity(id || '');
  const [returnEntries, setReturnEntries] = useState<Array<{ key: string; data: ReturnData }>>([]);
  const [currentFilter, setCurrentFilter] = useState<string | null>(filterFromUrl || null);

  useEffect(() => {
    if (!returnData) return;

    let filteredData: Record<string, ReturnData>;

    switch (currentFilter) {
      case 'succeeded':
        filteredData = Object.fromEntries(
          Object.entries(returnData).filter(([, value]) => (value as ReturnData).result === true)
        ) as Record<string, ReturnData>;
        break;
      case 'failed':
        filteredData = Object.fromEntries(
          Object.entries(returnData).filter(([, value]) => (value as ReturnData).result === false)
        ) as Record<string, ReturnData>;
        break;
      // Like the counts, these two leave out states that failed.
      case 'changed':
        filteredData = Object.fromEntries(
          Object.entries(returnData).filter(
            ([, value]) =>
              (value as ReturnData).result === true &&
              (value as ReturnData).changes &&
              Object.keys((value as ReturnData).changes!).length > 0
          )
        ) as Record<string, ReturnData>;
        break;
      case 'unchanged':
        filteredData = Object.fromEntries(
          Object.entries(returnData).filter(
            ([, value]) =>
              (value as ReturnData).result === true &&
              (!(value as ReturnData).changes ||
                Object.keys((value as ReturnData).changes!).length === 0)
          )
        ) as Record<string, ReturnData>;
        break;
      default:
        filteredData = returnData as Record<string, ReturnData>;
    }

    const entries = Object.entries(filteredData)
      .map(([key, data]) => ({ key, data }))
      .sort((a, b) => {
        const ar =
          typeof a.data.__run_num__ === 'number' ? a.data.__run_num__ : Number.MAX_SAFE_INTEGER;
        const br =
          typeof b.data.__run_num__ === 'number' ? b.data.__run_num__ : Number.MAX_SAFE_INTEGER;
        return ar - br;
      });

    setReturnEntries(entries);
  }, [returnData, currentFilter]);

  const handleFilter = (type: string) => {
    const newFilter = currentFilter === type ? null : type;
    setCurrentFilter(newFilter);
    const newQuery = new URLSearchParams(location.search);
    if (newFilter) {
      newQuery.set('filter', newFilter);
    } else {
      newQuery.delete('filter');
    }
    navigate({ search: newQuery.toString() });
  };

  if (!id) {
    return <div>Error: ID is required</div>;
  }

  if (isLoading) {
    return <CircularProgress color="success" />;
  }

  if (error) {
    return <Alert severity="error">{errorMessage(error)}</Alert>;
  }

  // A highstate that fails to compile returns a list of errors.
  const hasStates = isDict(returnData) && Object.keys(returnData).length > 0;

  // add helper (place near the component, above return)
  const titleFromReturnKey = (key: string): string => {
    // key format example:
    // cmd_|-Update CA Trust Extract_|-update-ca-certificates --verbose_|-run
    const parts = key.split('_|-');
    if (parts.length < 2) return key;

    const second = parts[1] ?? '';
    // strip any trailing delimiters that can appear in odd cases
    return second.replaceAll('|-', '').trim() || key;
  };

  return (
    <Box
      sx={{
        p: 2.5,
        border: 1,
        borderColor: 'divider',
        borderRadius: 1,
        bgcolor: 'background.neutral',
      }}
    >
      <h1>Conformity Details</h1>
      <div style={{ marginBottom: '10px' }}>
        Minion ID: <Link to={`/minion/${returnId}`}>{returnId}</Link>
      </div>
      <div style={{ marginBottom: '10px' }}>
        Job ID: <Link to={`/job/${encodeURIComponent(returnJid)}`}>{returnJid}</Link>
      </div>
      <div style={{ marginBottom: '10px' }}>
        Function: <Link to={`/returns/?fun=${fun}`}>{fun}</Link>
      </div>
      <div style={{ marginBottom: '10px' }}>
        Status:
        <Chip
          variant="outlined"
          label={success?.toString() || 'N/A'}
          color={success?.toString() === 'true' ? 'success' : 'error'}
        />
      </div>
      {hasStates && (
        <>
          <div style={{ marginBottom: '10px' }}>
            Succeeded:
            <Chip
              variant={currentFilter === 'succeeded' ? 'filled' : 'outlined'}
              label={trueCount?.toString() || 'N/A'}
              color={trueCount > 0 ? 'success' : 'error'}
              onClick={() => handleFilter('succeeded')}
            />
          </div>
          <div style={{ marginBottom: '10px' }}>
            Failed:
            <Chip
              variant={currentFilter === 'failed' ? 'filled' : 'outlined'}
              label={falseCount?.toString() || 'N/A'}
              color={falseCount === 0 ? 'success' : 'error'}
              onClick={() => handleFilter('failed')}
            />
          </div>
          <div style={{ marginBottom: '10px' }}>
            Changed:
            <Chip
              variant={currentFilter === 'changed' ? 'filled' : 'outlined'}
              label={changedCount?.toString() || 'N/A'}
              color={changedCount === 0 ? 'info' : 'warning'}
              onClick={() => handleFilter('changed')}
            />
          </div>
          <div style={{ marginBottom: '10px' }}>
            Unchanged:
            <Chip
              variant={currentFilter === 'unchanged' ? 'filled' : 'outlined'}
              label={unchangedCount?.toString() || 'N/A'}
              color={unchangedCount === 0 ? 'warning' : 'info'}
              onClick={() => handleFilter('unchanged')}
            />
          </div>
        </>
      )}
      <div style={{ marginBottom: '10px' }}>Start Time: {formatTime(alterTime)}</div>
      <div style={{ marginTop: '20px' }}>
        <div style={{ marginTop: '20px' }}>
          <h2>Returns:</h2>

          {!hasStates && (
            <>
              <Alert severity="error" sx={{ mb: 2 }}>
                The highstate failed to run, so it returned no states.
              </Alert>
              <SaltOutput output={formatMinion(returnId, returnData, true)} data={returnData} />
            </>
          )}
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
            {(hasStates ? returnEntries : []).map(({ key, data }) => {
              const runNum = typeof data.__run_num__ === 'number' ? data.__run_num__ : undefined;

              return (
                <Accordion key={key} disableGutters>
                  <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, width: '100%' }}>
                      <Typography sx={{ fontFamily: 'monospace', flexGrow: 1 }}>
                        {titleFromReturnKey(key)}
                      </Typography>

                      {typeof runNum === 'number' && (
                        <Chip size="small" variant="outlined" label={`Run: ${runNum}`} />
                      )}

                      <Chip
                        size="small"
                        variant="outlined"
                        label={String(data.result)}
                        color={data.result ? 'success' : 'error'}
                      />
                    </Box>
                  </AccordionSummary>

                  <AccordionDetails>
                    <SaltOutput output={formatState(key, { ...data })} data={data} />
                  </AccordionDetails>
                </Accordion>
              );
            })}
          </Box>
        </div>
      </div>
    </Box>
  );
};

export default ConformityDetailsPage;
