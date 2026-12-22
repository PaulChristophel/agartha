import React from 'react';

import Alert from '@mui/material/Alert';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';

import useAnsibleFacts from 'src/hooks/saltMinion/useAnsibleFacts.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import FactsSummary from '../inventories/FactsSummary.tsx';

/** The facts that the last playbook on a minion gathered there. */
const AnsibleFactsView: React.FC<{ minion: string }> = ({ minion }) => {
  const { data, isLoading, error } = useAnsibleFacts(minion);
  if (isLoading) {
    return <CircularProgress color="success" />;
  }
  if (error) {
    return <Alert severity="warning">{errorMessage(error)}</Alert>;
  }
  if (!data) {
    return (
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        No playbook has gathered facts on this minion yet. Playbooks that run on the minion with
        gather_facts, which is on by default, or the setup module do.
      </Typography>
    );
  }
  return (
    <>
      <Typography variant="subtitle2" sx={{ mb: 1 }}>
        Facts from {data.run_name}, {formatTime(data.facts_at)}
      </Typography>
      <FactsSummary facts={data.facts} />
    </>
  );
};

export default AnsibleFactsView;
