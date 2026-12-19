import {
  load,
  omapTag,
  loadAll,
  mergeTag,
  pairsTag,
  binaryTag,
  intCoreTag,
  CORE_SCHEMA,
  timestampTag,
  legacyMapTag,
} from 'js-yaml';

// js-yaml 5 defaults to the bare YAML 1.2 core schema, which silently turns merge keys (`<<: *x`)
// into literal `<<` entries. Pillar data is sent to Salt, so keep the js-yaml 4 default behavior.
const PILLAR_SCHEMA = CORE_SCHEMA.withTags(
  // js-yaml 4 also accepted binary and signed prefixed integers without an explicit !!int tag.
  {
    ...intCoreTag,
    resolve: (source, _isExplicit, tagName) => intCoreTag.resolve(source, true, tagName),
  },
  legacyMapTag,
  // Plain objects rather than Set, which JSON.stringify would serialize as {}.
  { ...legacyMapTag, tagName: 'tag:yaml.org,2002:set' },
  timestampTag,
  mergeTag,
  binaryTag,
  omapTag,
  pairsTag
);

export function loadPillar(source: string): unknown {
  // js-yaml 5 throws on input without a document, such as a pillar that is entirely commented out.
  if (loadAll(source, { schema: PILLAR_SCHEMA }).length === 0) {
    return source.trim() === '' ? undefined : null;
  }
  return load(source, { schema: PILLAR_SCHEMA });
}
