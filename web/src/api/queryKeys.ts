export type QueryKey = readonly [string, ...unknown[]];

export const queryKeys = {
  auth: {
    methods: () => ['auth', 'methods'] as const,
    session: () => ['auth', 'session'] as const,
    twoFactor: () => ['auth', 'two-factor'] as const,
    user: (userId: string) => ['auth', 'user', userId] as const,
  },
  versions: {
    all: () => ['versions'] as const,
    status: () => ['versions', 'status'] as const,
    changelog: () => ['versions', 'changelog'] as const,
  },
  saltKeys: {
    all: () => ['salt-keys'] as const,
    detail: (id: string) => ['salt-keys', id] as const,
    fingerprints: (names: string[]) => ['salt-key-fingerprints', names] as const,
  },
  saltMinions: {
    all: () => ['salt-minions'] as const,
    list: (params: object) => ['salt-minions', 'list', params] as const,
    byId: (id: string) => ['salt-minions', 'id', id] as const,
    byUUID: (id: string) => ['salt-minions', 'uuid', id] as const,
    ansibleFacts: (id: string) => ['salt-minions', 'ansible-facts', id] as const,
  },
  saltCache: {
    all: () => ['salt-cache'] as const,
    list: (params: object) => ['salt-cache', 'list', params] as const,
    detail: (bank: string, key: string) => ['salt-cache', bank, key] as const,
  },
  commands: {
    all: () => ['salt-commands'] as const,
    submission: (client: string, fun: string, target?: string) =>
      ['salt-commands', client, fun, target] as const,
  },
  jids: {
    all: () => ['jids'] as const,
    list: (params: object) => ['jids', 'list', params] as const,
    detail: (id: string) => ['jids', id] as const,
  },
  jobs: {
    counts: (jids: string[], at: number) => ['job-counts', jids, at] as const,
    detail: (id: string) => ['job-details', id] as const,
    running: (id: string) => ['job-details', id, 'running'] as const,
    masterRun: (id: string) => ['job-details', id, 'master-run'] as const,
    output: (jid: string, minion: string, field: string, at: string | null) =>
      ['job-output', jid, minion, field, at] as const,
    progress: (run: string) => ['playbook-progress', run] as const,
  },
  teams: {
    list: (all: boolean) => ['teams', all] as const,
    users: () => ['teams', 'users'] as const,
    saltGroups: () => ['teams', 'saltGroups'] as const,
  },
  inventories: {
    all: () => ['inventories'] as const,
    detail: (id: string) => ['inventories', id] as const,
    statuses: (id: string) => ['inventories', id, 'statuses'] as const,
  },
  savedFilters: {
    all: () => ['saved-filters'] as const,
    ofPage: (page: string) => ['saved-filters', page] as const,
  },
  freezes: {
    all: () => ['freezes'] as const,
    jobs: () => ['freeze-jobs'] as const,
  },
  savedJobs: {
    all: () => ['saved-jobs'] as const,
  },
  runs: {
    all: () => ['runs'] as const,
    detail: (id: string) => ['runs', 'detail', id] as const,
    ofJob: (job: number) => ['runs', 'job', job] as const,
    waiting: () => ['runs', 'waiting'] as const,
    queued: () => ['runs', 'queued'] as const,
    mine: () => ['runs', 'mine'] as const,
  },
  dashboard: {
    quietMinions: (days: number, minions: string[]) =>
      ['dashboard', 'quiet-minions', days, minions] as const,
    alerts: () => ['dashboard', 'alerts'] as const,
    devices: () => ['dashboard', 'devices'] as const,
    syncProblems: () => ['dashboard', 'sync-problems'] as const,
  },
  schedules: {
    all: () => ['schedules'] as const,
    list: () => ['schedules', 'list'] as const,
    runs: (id: number) => ['schedules', 'runs', id] as const,
    channels: () => ['notification-channels'] as const,
  },
  credentials: {
    all: () => ['credentials'] as const,
    list: (everyone: boolean) => ['credentials', everyone] as const,
    status: () => ['credentials', 'status'] as const,
    types: () => ['credentials', 'types'] as const,
  },
  tokens: {
    all: () => ['api-tokens'] as const,
    list: (everyone: boolean) => ['api-tokens', everyone] as const,
    limits: () => ['api-token-limits'] as const,
    jobs: (account: number) => ['api-token-jobs', account] as const,
  },
  auditLog: {
    list: (params: object) => ['audit-log', params] as const,
  },
  saltAccess: {
    all: () => ['salt-access'] as const,
    permissions: (user?: number) => ['salt-access', 'permissions', user] as const,
  },
  preferences: {
    all: () => ['preferences'] as const,
  },
  playbooks: {
    all: () => ['playbooks'] as const,
    list: () => ['playbooks', 'list'] as const,
    detail: (id: string, version: string | null) => ['playbooks', 'detail', id, version] as const,
    versions: (id: number) => ['playbooks', 'versions', id] as const,
  },
  saltTrees: {
    all: () => ['salt-trees'] as const,
    list: (kind: string) => ['salt-trees', 'list', kind] as const,
    detail: (id: string, version: string | null) => ['salt-trees', 'detail', id, version] as const,
    versions: (id: number) => ['salt-trees', 'versions', id] as const,
  },
  masterFiles: {
    list: (kind: string) => ['master-files', kind] as const,
    file: (kind: string, saltenv: string, path: string) =>
      ['master-files', kind, saltenv, path] as const,
  },
  saltEvents: {
    all: () => ['salt-events'] as const,
    list: (params: object) => ['salt-events', 'list', params] as const,
    detail: (id: number) => ['salt-events', id] as const,
  },
  saltReturns: {
    all: () => ['salt-returns'] as const,
    history: (days: number, functions: string[]) =>
      ['salt-returns', 'history', days, functions] as const,
    list: (params: object) => ['salt-returns', 'list', params] as const,
    detail: (jid: string, id: string, loadReturn: boolean, loadFullRet: boolean) =>
      ['salt-returns', jid, id, loadReturn, loadFullRet] as const,
  },
  highStates: {
    all: () => ['high-states'] as const,
    detail: (id: string, loadReturn: boolean, loadFullRet: boolean) =>
      ['high-states', id, loadReturn, loadFullRet] as const,
  },
  conformity: {
    all: () => ['conformity'] as const,
    lists: () => ['conformity', 'list'] as const,
    list: (params: object) => ['conformity', 'list', params] as const,
    // Below lists, so that a refresh reloads it too.
    summary: () => ['conformity', 'list', 'summary'] as const,
    history: () => ['conformity', 'list', 'history'] as const,
    failingStates: () => ['conformity', 'list', 'failing-states'] as const,
    failingStateMinions: (state: object) =>
      ['conformity', 'list', 'failing-states', state] as const,
    refresh: () => ['conformity', 'refresh', 'status'] as const,
  },
} satisfies Record<string, Record<string, (...args: never[]) => QueryKey>>;
