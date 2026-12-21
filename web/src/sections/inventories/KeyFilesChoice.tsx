import React from 'react';

import Radio from '@mui/material/Radio';
import FormLabel from '@mui/material/FormLabel';
import RadioGroup from '@mui/material/RadioGroup';
import FormControl from '@mui/material/FormControl';
import FormControlLabel from '@mui/material/FormControlLabel';

interface KeyFilesChoiceProps {
  /** The paths of SSH keys that an inventory names. */
  paths: string[];
  keep: boolean;
  onChange: (keep: boolean) => void;
}

/** Asks what to do with the paths of SSH keys, which are files on the computer that runs Ansible. */
const KeyFilesChoice: React.FC<KeyFilesChoiceProps> = ({ paths, keep, onChange }) =>
  paths.length > 0 && (
    <FormControl>
      <FormLabel id="key-files">
        The inventory names files with SSH keys: {paths.slice(0, 5).join(', ')}
        {paths.length > 5 && ', …'}. The keys themselves aren’t in it.
      </FormLabel>
      <RadioGroup
        aria-labelledby="key-files"
        value={keep ? 'keep' : 'credentials'}
        onChange={(_, value) => onChange(value === 'keep')}
      >
        <FormControlLabel
          value="credentials"
          control={<Radio />}
          label="Use SSH keys from the Credentials page, and leave out these paths"
        />
        <FormControlLabel
          value="keep"
          control={<Radio />}
          label="Keep the paths, because the files are on the runner"
        />
      </RadioGroup>
    </FormControl>
  );

export default KeyFilesChoice;
