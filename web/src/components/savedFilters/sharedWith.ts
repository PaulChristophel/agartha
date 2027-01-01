import type { SavedFilter } from 'src/hooks/savedFilters/useSavedFilters.ts';

/** Says whose filter it is and who else has it. */
export function sharedWith({ owner, shared, teams }: SavedFilter): string {
  const others = shared ? 'everyone' : teams.map(({ team }) => team).join(', ');
  return others ? `By ${owner}, shared with ${others}` : `By ${owner}`;
}
