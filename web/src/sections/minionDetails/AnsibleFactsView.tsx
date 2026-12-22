import React from 'react';

import Typography from '@mui/material/Typography';

import type { AnsibleFacts } from 'src/hooks/saltMinion/useAnsibleFacts.ts';

import formatTime from 'src/utils/formatTime.ts';

import FactsSummary from '../inventories/FactsSummary.tsx';

/** The facts that the last playbook on a minion gathered there. */
const AnsibleFactsView: React.FC<{ facts: AnsibleFacts }> = ({ facts }) => (
  <>
    <Typography variant="subtitle2" sx={{ mb: 1 }}>
      Facts from {facts.run_name}, {formatTime(facts.facts_at)}
    </Typography>
    <FactsSummary facts={facts.facts} />
  </>
);

export default AnsibleFactsView;
