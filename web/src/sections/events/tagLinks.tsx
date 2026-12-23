import React from 'react';
import { Link } from 'react-router-dom';

import { minionOf } from './minionOf.ts';

const RETURN = /salt\/job\/(\d+)\/(?:ret|sub)\/([^/]+)/;
const JOB = /salt\/run\/(\d+)\/(?:ret|new)|(\d{20})/;

/** The tag of an event, as a link to the return or job that it is about. */
export const EventTag: React.FC<{ tag: string }> = ({ tag }) => {
  const [, returned, minion] = tag.match(RETURN) ?? [];
  if (returned) {
    return <Link to={`/return/${returned}/${encodeURIComponent(minion)}/`}>{tag}</Link>;
  }
  const job = tag.match(JOB)?.slice(1).find(Boolean);
  return job ? <Link to={`/job/${job}`}>{tag}</Link> : tag;
};

export const EventMinion: React.FC<{ tag: string }> = ({ tag }) => {
  const minion = minionOf(tag);
  return minion ? <Link to={`/minion/${encodeURIComponent(minion)}/`}>{minion}</Link> : null;
};
