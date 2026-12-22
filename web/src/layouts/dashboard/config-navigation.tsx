import SvgColor from 'src/components/svg-color';

// ----------------------------------------------------------------------

interface NavDivider {
  type: 'divider';
}

export interface NavLink {
  type?: undefined;
  title: string;
  path: string;
  icon: React.ReactNode;
  external?: boolean;
  /** Hides the link from everyone else. */
  superuser?: boolean;
  /** Hides the link from users who may only read some minions. */
  fullAccess?: boolean;
}

const icon = (name: string) => (
  <SvgColor src={`/assets/icons/navbar/${name}.svg`} sx={{ width: 1, height: 1 }} />
);

const navConfig: (NavLink | NavDivider)[] = [
  {
    title: 'dashboard',
    path: '/',
    icon: icon('ic_analytics'),
  },
  {
    title: 'conformity',
    path: '/conformity',
    icon: icon('ic_lock'),
  },
  {
    title: 'events',
    path: '/events',
    icon: icon('ic_events'),
    fullAccess: true,
  },
  {
    title: 'jobs',
    path: '/jobs',
    icon: icon('ic_jobs'),
  },
  {
    title: 'keys',
    path: '/keys',
    icon: icon('ic_key'),
  },
  {
    title: 'minions',
    path: '/minions',
    icon: icon('ic_minion'),
  },
  {
    title: 'playbooks',
    path: '/playbooks',
    icon: icon('ic_playbook'),
  },
  {
    title: 'returns',
    path: '/returns',
    icon: icon('ic_return'),
  },
  {
    title: 'run',
    path: '/run',
    icon: icon('ic_run'),
  },
  {
    title: 'saved jobs',
    path: '/saved-jobs',
    icon: icon('ic_saved'),
  },
  {
    title: 'inventories',
    path: '/inventories',
    icon: icon('ic_inventory'),
  },
  {
    title: 'schedules',
    path: '/schedules',
    icon: icon('ic_schedule'),
  },
  {
    title: 'credentials',
    path: '/credentials',
    icon: icon('ic_credential'),
  },
  {
    title: 'teams',
    path: '/teams',
    icon: icon('ic_team'),
  },
  {
    type: 'divider', // Custom type to represent the horizontal line
  },
  {
    title: 'administration',
    path: '/admin',
    icon: icon('ic_lock'),
    superuser: true,
  },
  {
    title: 'audit log',
    path: '/audit-log',
    icon: icon('ic_audit'),
    superuser: true,
  },
  {
    title: 'help',
    path: '/help',
    icon: icon('ic_help'),
  },
  {
    title: 'API docs',
    external: true,
    path: '/docs',
    icon: icon('ic_docs'),
  },
];

export default navConfig;
