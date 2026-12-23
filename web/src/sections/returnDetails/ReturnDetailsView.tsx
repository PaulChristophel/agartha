import { Link, useParams } from 'react-router-dom';

import Chip from '@mui/material/Chip';

import useSaltReturn from 'src/hooks/saltReturn/useSaltReturn.ts';

import formatTime from 'src/utils/formatTime.ts';
import { formatPayload } from 'src/utils/saltOutput.ts';
import { functionLabel } from 'src/utils/saltFunctions.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';
import DetailsPage from 'src/components/DetailsPage.tsx';

export default function ReturnDetailsPage() {
  const { jid = '', id = '' } = useParams();
  const { alterTime, fun, fullRet, success, isLoading, error } = useSaltReturn(
    jid,
    id,
    false,
    true
  );
  const minion = <Link to={`/minion/${encodeURIComponent(id)}`}>{id}</Link>;
  const job = <Link to={`/job/${encodeURIComponent(jid)}`}>{jid}</Link>;

  return (
    <DetailsPage
      title="Return details"
      isLoading={isLoading}
      error={error}
      missing={
        <>
          No return of {minion} for job {job} is on record. The minion may not have answered yet.
        </>
      }
      details={[
        ['Minion', minion],
        ['Job ID', job],
        [
          'Function',
          <Link to={`/returns/?fun=${encodeURIComponent(fun)}`}>{functionLabel(fun)}</Link>,
        ],
        [
          'Status',
          <Chip
            variant="outlined"
            label={success ? 'Succeeded' : 'Failed'}
            color={success ? 'success' : 'error'}
          />,
        ],
        ['Returned', formatTime(alterTime)],
      ]}
    >
      <SaltOutput name={`${id}-${jid}`} output={formatPayload(fullRet)} data={fullRet} />
    </DetailsPage>
  );
}
