import { useSession } from 'src/api/session.ts';
import { isFullAccess, useSaltAccess } from 'src/api/saltAccess.ts';

import navConfig from './config-navigation';

/** The menu without the links that the user can't use. */
export default function useNavConfig() {
  const superuser = useSession().authUser?.is_superuser ?? false;
  const fullAccess = isFullAccess(useSaltAccess());
  return navConfig.filter(
    (item) =>
      item.type === 'divider' ||
      ((!item.superuser || superuser) && (!item.fullAccess || fullAccess))
  );
}
