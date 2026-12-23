import React from 'react';

import Typography from '@mui/material/Typography';

const SHOWN = 10;

/** Lists the first names in full and counts the rest, for confirming an action on many things. */
const NameList: React.FC<{ names: string[] }> = ({ names }) => (
  <Typography component="ul" variant="body2" sx={{ m: 0, pl: 3, overflowWrap: 'anywhere' }}>
    {names.slice(0, SHOWN).map((name) => (
      <li key={name}>{name}</li>
    ))}
    {names.length > SHOWN && <li>and {names.length - SHOWN} more</li>}
  </Typography>
);

export default NameList;
