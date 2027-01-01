import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { isDict } from 'src/utils/ansi.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { queryKeys } from 'src/api/queryKeys.ts';
import { apiClient, isApiError } from 'src/api/client.ts';

export type TeamRole = 'use' | 'edit';

/** What a team may do with something. */
export interface TeamShare {
  team_id: number;
  team: string;
  role: TeamRole;
}

/** With whom something is shared. */
export interface Sharing {
  /** With everyone. */
  shared: boolean;
  teams: TeamShare[];
}

export interface TeamMember {
  user_id: number;
  username: string;
  name: string;
  /** Whether the member may change the team. */
  admin: boolean;
  /** Whether the member was added by hand. */
  added: boolean;
  /** Whether the member is in one of the LDAP groups. */
  directory: boolean;
}

export interface TeamInput {
  name: string;
  description: string;
  /** LDAP groups whose users are members. */
  groups: string[];
}

export interface Team extends TeamInput {
  id: number;
  /** Groups in Salt's external_auth whose permissions the members get. */
  salt_groups: string[];
  members: TeamMember[];
  /** Whether the user is in the team. */
  member: boolean;
  editable: boolean;
}

export interface KnownUser {
  username: string;
  name: string;
}

const URL = '/api/v1/teams';

/** Tells whether everyone who gets something can also use what it needs. */
export const reachesAll = (needed: Sharing | undefined, { shared, teams }: Sharing) =>
  !needed ||
  needed.shared ||
  (!shared && teams.every(({ team_id }) => needed.teams.some((team) => team.team_id === team_id)));

/** The teams of the user, or all of them for superusers. */
export const useTeams = (all = false) =>
  useQuery({
    queryKey: queryKeys.teams.list(all),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Team[]>(URL, { params: all ? { all } : undefined, signal })).data,
  });

/** Everyone who can be added to a team. */
export const useKnownUsers = () =>
  useQuery({
    queryKey: queryKeys.teams.users(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<KnownUser[]>(`${URL}/users`, { signal })).data,
  });

/** Starts the names of the groups in Salt whose members Agartha chooses. */
const AGARTHA_PREFIX = 'agartha/';

/** Tells whether teams can get the permissions of a group in Salt, which is no LDAP group then. */
export const isAgarthaGroup = (name: string) => name.startsWith(AGARTHA_PREFIX);

export interface SaltGroup {
  name: string;
  /** What the group may run, as written in Salt's configuration. */
  rules: unknown;
}

/** The groups in Salt's external_auth, which marks them with a % at the end of the name. */
export const useSaltGroups = () =>
  useQuery({
    queryKey: queryKeys.teams.saltGroups(),
    queryFn: async ({ signal }): Promise<SaltGroup[]> => {
      try {
        const { data } = await apiClient.post<{ return: unknown[] }>(
          '/api/v1/netapi/',
          // Salt only reads the arguments of runners if both keys are there.
          [{ client: 'runner', fun: 'config.get', arg: ['external_auth:agartha'], kwarg: {} }],
          { signal }
        );
        const [rules] = data.return;
        // Without this section, the answer is empty. Any other text is a problem.
        if (rules === '') return [];
        if (!isDict(rules)) throw new Error('Salt didn’t return its external_auth.');
        return Object.entries(rules)
          .filter(([name]) => name.endsWith('%'))
          .map(([name, value]) => ({ name: name.replace(/%+$/, ''), rules: value }))
          .filter(({ name }) => name)
          .sort((a, b) => a.name.localeCompare(b.name));
      } catch (error) {
        if (isApiError(error) && error.status === 401) {
          throw new Error('Your Salt permissions don’t let you use the runner config.get.', {
            cause: error,
          });
        }
        throw error;
      }
    },
    retry: false,
  });

/** Creates a team for each LDAP group. One that fails doesn't keep the others from being created. */
export const useAddTeams = () => {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (groups: string[]) => {
      const problems: string[] = [];
      for (const group of groups) {
        try {
          await apiClient.post(URL, { name: group, description: '', groups: [group] });
        } catch (error) {
          problems.push(`${group}: ${errorMessage(error)}`);
        }
      }
      if (problems.length > 0) throw new Error(problems.join('\n'));
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['teams'] }),
  });
};

function useTeamChange<T>(change: (input: T) => Promise<unknown>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: change,
    // A team decides what its members see everywhere.
    onSuccess: () => queryClient.invalidateQueries(),
  });
}

/** Creates a team, or changes the one with the given ID. */
export const useSaveTeam = () =>
  useTeamChange(({ id, input }: { id?: number; input: TeamInput }) =>
    id === undefined ? apiClient.post(URL, input) : apiClient.put(`${URL}/${id}`, input)
  );

/** Chooses what the members of a team may run in Salt. */
export const useSetSaltGroups = () =>
  useTeamChange(({ team, groups }: { team: number; groups: string[] }) =>
    apiClient.put(`${URL}/${team}/salt_groups`, { salt_groups: groups })
  );

export const useDeleteTeam = () => useTeamChange((id: number) => apiClient.delete(`${URL}/${id}`));

/** Adds a member, or changes whether one is an admin. */
export const useAddMember = () =>
  useTeamChange(({ team, ...member }: { team: number; username: string; admin: boolean }) =>
    apiClient.post(`${URL}/${team}/members`, member)
  );

export const useRemoveMember = () =>
  useTeamChange(({ team, user }: { team: number; user: number }) =>
    apiClient.delete(`${URL}/${team}/members/${user}`)
  );
