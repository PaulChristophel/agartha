import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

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
