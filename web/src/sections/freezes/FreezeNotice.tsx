import Alert from '@mui/material/Alert';

import { useFreezes } from 'src/hooks/freezes/useFreezes.ts';

import formatTime from 'src/utils/formatTime.ts';

import HelpLink from 'src/components/HelpLink.tsx';

/** Warns while a change freeze is on, because what people start by hand still runs. */
const FreezeNotice: React.FC = () => {
  const { data: freezes = [] } = useFreezes();
  const active = freezes.filter((freeze) => freeze.active);
  if (active.length === 0) return null;
  return (
    <Alert severity="warning">
      {active.map((freeze) => (
        <div key={freeze.id}>
          Change freeze <strong>{freeze.name}</strong> until{' '}
          {formatTime(freeze.active_until ?? undefined)}. {freeze.reason}
        </div>
      ))}
      Scheduled jobs, webhooks and API tokens wait or are skipped. What you start yourself still
      runs. <HelpLink to="scheduling#change-freezes">How freezes work</HelpLink>
    </Alert>
  );
};

export default FreezeNotice;
