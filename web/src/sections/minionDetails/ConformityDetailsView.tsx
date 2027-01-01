import { useParams } from 'react-router-dom';
import React, { useMemo, useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import CircularProgress from '@mui/material/CircularProgress';

import useHighState from 'src/hooks/highState/useHighState.ts';

import { formatPayload } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { isApiError } from 'src/api/client.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

import { statesOf } from '../conformityDetails/states.ts';
import StateList from '../conformityDetails/StateList.tsx';
import useFilterParam from '../conformityDetails/useFilterParam.ts';

/** The states of the minion's last highstate, and everything that it returned. */
const ConformityDetailsView: React.FC = () => {
  const { id = '' } = useParams();
  const [filter, setFilter] = useFilterParam();
  const [showsOutput, setShowsOutput] = useState(false);
  const { returnData, fullRet, isLoading, error } = useHighState(id, true, true);
  const states = useMemo(() => statesOf(returnData), [returnData]);

  if (isLoading) {
    return <CircularProgress color="success" />;
  }

  if (isApiError(error) && error.status === 404) {
    return <Alert severity="info">This minion has no highstate on record.</Alert>;
  }

  if (error) {
    return <Alert severity="error">{errorMessage(error)}</Alert>;
  }

  const failedToRun = states.length === 0;

  return (
    <Stack spacing={2}>
      {!failedToRun && (
        <Button
          size="small"
          onClick={() => setShowsOutput(!showsOutput)}
          sx={{ alignSelf: 'flex-end' }}
        >
          {showsOutput ? 'Show states' : 'Show full output'}
        </Button>
      )}
      {(failedToRun || !showsOutput) && (
        <StateList states={states} filter={filter} onFilter={setFilter} minion={id} />
      )}
      {(failedToRun || showsOutput) && (
        <SaltOutput name={`${id}-highstate`} output={formatPayload(fullRet)} data={fullRet} />
      )}
    </Stack>
  );
};

export default ConformityDetailsView;
