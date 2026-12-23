import React, { useMemo } from 'react';
import { Link, useParams } from 'react-router-dom';

import Chip from '@mui/material/Chip';

import useHighState from 'src/hooks/highState/useHighState.ts';

import formatTime from 'src/utils/formatTime.ts';
import { formatMinion } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';
import DetailsPage from 'src/components/DetailsPage.tsx';

import StateList from './StateList.tsx';
import useFilterParam from './useFilterParam.ts';
import { statesOf, statusOf } from './states.ts';
import { STATUSES } from '../conformity/status.ts';

const ConformityDetailsPage: React.FC = () => {
  const { id = '' } = useParams();
  const [filter, setFilter] = useFilterParam();
  const { alterTime, fun, returnJid, returnData, isLoading, error } = useHighState(id, true, false);

  const states = useMemo(() => statesOf(returnData), [returnData]);
  const status = STATUSES[statusOf(states)];
  const minion = <Link to={`/minion/${encodeURIComponent(id)}`}>{id}</Link>;

  return (
    <DetailsPage
      title="Conformity details"
      isLoading={isLoading}
      error={error}
      missing={<>{minion} has no highstate on record.</>}
      details={[
        ['Minion', minion],
        ['Job ID', <Link to={`/job/${encodeURIComponent(returnJid)}`}>{returnJid}</Link>],
        ['Function', <Link to={`/returns/?fun=${encodeURIComponent(fun)}`}>{fun}</Link>],
        ['Status', <Chip variant="outlined" label={status.label} color={status.color} />],
        ['Returned', formatTime(alterTime)],
      ]}
    >
      <StateList states={states} filter={filter} onFilter={setFilter} minion={id} />
      {states.length === 0 && (
        <SaltOutput
          name={`${id}-highstate`}
          output={formatMinion(id, returnData, true)}
          data={returnData}
        />
      )}
    </DetailsPage>
  );
};

export default ConformityDetailsPage;
