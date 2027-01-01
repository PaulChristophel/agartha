import React from 'react';

import Typography from '@mui/material/Typography';

const SHOWN = 10;

/**
 * Lists the first names in full and counts the rest, for confirming an action on many things. With
 * all, it lists every name in a box that scrolls.
 */
const NameList: React.FC<{ names: string[]; all?: boolean }> = ({ names, all = false }) => (
  <Typography
    component="ul"
    variant="body2"
    tabIndex={all ? 0 : undefined}
    sx={{
      m: 0,
      pl: 3,
      overflowWrap: 'anywhere',
      maxHeight: all ? 240 : undefined,
      overflowY: 'auto',
    }}
  >
    {(all ? names : names.slice(0, SHOWN)).map((name) => (
      <li key={name}>{name}</li>
    ))}
    {!all && names.length > SHOWN && <li>and {names.length - SHOWN} more</li>}
  </Typography>
);

export default NameList;
