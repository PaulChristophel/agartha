import React from 'react';

import SyncCard from './SyncCard.tsx';
import KeysWidget from './KeysWidget.tsx';
import TokensCard from './TokensCard.tsx';
import WaitingCard from './WaitingCard.tsx';
import DevicesCard from './DevicesCard.tsx';
import ActivityCard from './ActivityCard.tsx';
import FailuresCard from './FailuresCard.tsx';
import ProblemsCard from './ProblemsCard.tsx';
import StatusWidget from './StatusWidget.tsx';
import UpcomingCard from './UpcomingCard.tsx';
import QuietMinionsCard from './QuietMinionsCard.tsx';
import ConformityWidget from './ConformityWidget.tsx';

const SMALL = { xs: 12, sm: 6, md: 4, lg: 3 };
const WIDE = { xs: 12, md: 6, xl: 3 };

export interface DashboardCardInfo {
  /** Stored in the preferences: never change it. */
  id: string;
  title: string;
  size: typeof SMALL | typeof WIDE;
  element: React.ReactElement;
  superuserOnly?: boolean;
}

/** The cards of the dashboard in their usual order. */
export const CARDS: DashboardCardInfo[] = [
  { id: 'waiting', title: 'Waiting for you', size: WIDE, element: <WaitingCard /> },
  { id: 'problems', title: 'Open problems', size: WIDE, element: <ProblemsCard /> },
  { id: 'failures', title: 'Recent failures', size: WIDE, element: <FailuresCard /> },
  { id: 'upcoming', title: 'Coming up', size: WIDE, element: <UpcomingCard /> },
  { id: 'quiet_minions', title: 'Quiet minions', size: WIDE, element: <QuietMinionsCard /> },
  { id: 'devices', title: 'Devices', size: WIDE, element: <DevicesCard /> },
  { id: 'sync', title: 'Sync problems', size: WIDE, element: <SyncCard /> },
  {
    id: 'activity',
    title: 'Recent activity',
    size: WIDE,
    element: <ActivityCard />,
    superuserOnly: true,
  },
  { id: 'tokens', title: 'Expiring soon', size: WIDE, element: <TokensCard /> },
  { id: 'conformity', title: 'Conformity', size: SMALL, element: <ConformityWidget /> },
  { id: 'keys', title: 'Keys', size: SMALL, element: <KeysWidget /> },
  { id: 'status', title: 'Status', size: SMALL, element: <StatusWidget /> },
];
