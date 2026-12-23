import { useSession } from 'src/api/session.ts';
import { isFullAccess, useSaltAccess } from 'src/api/saltAccess.ts';

import navConfig, { type NavGroup } from './config-navigation';

/** The menu without the links that the user can't use. */
export default function useNavConfig(): NavGroup[] {
  const superuser = useSession().authUser?.is_superuser ?? false;
  const fullAccess = isFullAccess(useSaltAccess());
  return navConfig
    .map((group) => ({
      ...group,
      links: group.links.filter(
        (link) => (!link.superuser || superuser) && (!link.fullAccess || fullAccess)
      ),
    }))
    .filter((group) => group.links.length > 0);
}
