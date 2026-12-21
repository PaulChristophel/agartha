import React from 'react';
import { useParams } from 'react-router-dom';

import Alert from '@mui/material/Alert';
import CircularProgress from '@mui/material/CircularProgress';

import useHighState from 'src/hooks/highState/useHighState.ts';

import { formatPayload } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

interface ConformityDetailsPageParams extends Record<string, string | undefined> {
  id: string;
}

const ConformityDetailsPage: React.FC = () => {
  const { id } = useParams<ConformityDetailsPageParams>();

  const { fullRet, isLoading, error } = useHighState(id || '', false, true);

  if (!id) {
    return <div>Error: ID is required</div>;
  }

  if (isLoading) {
    return <CircularProgress color="success" />;
  }

  if (error) {
    return <Alert severity="error">{errorMessage(error)}</Alert>;
  }

  return <SaltOutput output={formatPayload(fullRet)} data={fullRet} />;
};

export default ConformityDetailsPage;
