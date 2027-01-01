import SvgColor from 'src/components/svg-color';

// ----------------------------------------------------------------------

export interface NavLink {
  title: string;
  path: string;
  icon: React.ReactNode;
  external?: boolean;
  /** Hides the link from everyone else. */
  superuser?: boolean;
  /** Hides the link from users who may only read some minions. */
  fullAccess?: boolean;
}

export interface NavGroup {
  title?: string;
  links: NavLink[];
}

const icon = (name: string) => (
  <SvgColor src={`/assets/icons/navbar/${name}.svg`} sx={{ width: 1, height: 1 }} />
);

const navConfig: NavGroup[] = [
  {
    links: [{ title: 'dashboard', path: '/', icon: icon('ic_analytics') }],
  },
  {
    title: 'Salt',
    links: [
      { title: 'minions', path: '/minions', icon: icon('ic_minion') },
      { title: 'conformity', path: '/conformity', icon: icon('ic_lock') },
      { title: 'keys', path: '/keys', icon: icon('ic_key') },
      { title: 'states', path: '/states', icon: icon('ic_states') },
      { title: 'pillar', path: '/pillar', icon: icon('ic_pillar') },
      { title: 'run', path: '/run', icon: icon('ic_run') },
      { title: 'saved jobs', path: '/saved-jobs', icon: icon('ic_saved') },
      { title: 'jobs', path: '/jobs', icon: icon('ic_jobs') },
      { title: 'returns', path: '/returns', icon: icon('ic_return') },
      { title: 'events', path: '/events', icon: icon('ic_events'), fullAccess: true },
      { title: 'functions', path: '/functions', icon: icon('ic_analytics'), fullAccess: true },
    ],
  },
  {
    title: 'Automation',
    links: [
      { title: 'playbooks', path: '/playbooks', icon: icon('ic_playbook') },
      { title: 'inventories', path: '/inventories', icon: icon('ic_inventory') },
      { title: 'schedules', path: '/schedules', icon: icon('ic_schedule') },
      { title: 'credentials', path: '/credentials', icon: icon('ic_credential') },
    ],
  },
  {
    title: 'Administration',
    links: [
      { title: 'teams', path: '/teams', icon: icon('ic_team') },
      { title: 'administration', path: '/admin', icon: icon('ic_lock'), superuser: true },
      { title: 'audit log', path: '/audit-log', icon: icon('ic_audit'), superuser: true },
    ],
  },
  {
    title: 'Help',
    links: [
      { title: 'help', path: '/help', icon: icon('ic_help') },
      { title: 'API docs', external: true, path: '/docs', icon: icon('ic_docs') },
    ],
  },
];

export default navConfig;
