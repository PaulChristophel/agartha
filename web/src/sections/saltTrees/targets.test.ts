import { it, expect, describe } from 'vitest';

import { toTarget, type TargetKind } from './targets.ts';

describe('toTarget', () => {
  it.each<[TargetKind, string, string]>([
    ['glob', ' web* ', 'web*'],
    ['grain', 'os:Ubuntu', 'G@os:Ubuntu'],
    ['grain', 'osfullname:Red Hat', 'G@osfullname:Red?Hat'],
    ['grain_pcre', 'osfullname:Red  Hat', 'P@osfullname:Red\\sHat'],
    ['grain', 'os:Ubuntu and web*', 'G@os:Ubuntu and web*'],
    ['list', 'web1, db1', 'L@web1,db1'],
    ['pcre', 'web\\d+', 'E@web\\d+'],
    ['pillar', 'role:web', 'I@role:web'],
    ['pillar_pcre', 'role:^(web|db)$', 'J@role:^(web|db)$'],
    ['ipcidr', '10.0.0.0/8', 'S@10.0.0.0/8'],
    ['nodegroup', 'group1', 'N@group1'],
    ['range', '%foo.bar', 'R@%foo.bar'],
    ['compound', 'web* and not G@os:Debian', 'web* and not G@os:Debian'],
    // Nobody gets a prefix twice.
    ['grain', 'G@os:Ubuntu', 'G@os:Ubuntu'],
    ['grain', 'P|@os|a', 'P|@os|a'],
    ['grain', 'not web1', 'not web1'],
    ['grain', '  ', ''],
  ])('reads %s %s', (kind, typed, target) => expect(toTarget(kind, typed)).toBe(target));
});
