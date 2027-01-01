import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Popover from '@mui/material/Popover';
import Tooltip from '@mui/material/Tooltip';
import TextField from '@mui/material/TextField';
import IconButton from '@mui/material/IconButton';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';
import InfoOutlinedIcon from '@mui/icons-material/InfoOutlined';
import Autocomplete, { createFilterOptions } from '@mui/material/Autocomplete';

import useDebounce from 'src/hooks/useDebounce.ts';
import useFetchFunKeys from 'src/hooks/saltReturn/useFetchFunKeys.ts';

import { runnableFunction } from 'src/utils/saltFunctions.ts';

import useFunctionDocs from './useFunctionDocs.ts';
import { hasTarget, type ClientType } from './command.ts';

const filterOptions = createFilterOptions<string>({ limit: 100 });

interface FunctionFieldProps {
  client: ClientType;
  tgt: string;
  tgtType: string;
  value: string;
  onChange: (value: string) => void;
}

/** Function name with completion from past returns and, once loaded, from Salt's own documentation. */
const FunctionField: React.FC<FunctionFieldProps> = ({ client, tgt, tgtType, value, onChange }) => {
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const { funKeys } = useFetchFunKeys(useDebounce(value, 300), 1);
  const { functionDocs, error, load } = useFunctionDocs(client);

  const documented = Object.keys(functionDocs?.docs ?? {});
  const used = hasTarget(client) ? funKeys.map(runnableFunction) : [];
  const options = [...new Set([...documented, ...used])].sort();

  const renderDocs = () => {
    if (error) return <Typography color="error">{error}</Typography>;
    if (!functionDocs) return <CircularProgress size={24} aria-label="Loading documentation" />;
    const doc = functionDocs.docs[value];
    return (
      <>
        <Typography variant="caption" sx={{ color: 'text.secondary' }}>
          {documented.length} functions loaded from {functionDocs.source}
        </Typography>
        {value ? (
          <Box component="pre" sx={{ m: 0, mt: 1, whiteSpace: 'pre-wrap', fontSize: 13 }}>
            {doc || `No documentation found for ${value}.`}
          </Box>
        ) : (
          <Typography sx={{ mt: 1 }}>Start typing a function name to see suggestions.</Typography>
        )}
      </>
    );
  };

  return (
    <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
      <Autocomplete
        freeSolo
        fullWidth
        options={options}
        filterOptions={filterOptions}
        inputValue={value}
        onInputChange={(_event, next) => onChange(next)}
        renderInput={(params) => (
          <TextField {...params} label="Function" placeholder="module.function" />
        )}
      />
      <Tooltip title="Load function names and documentation">
        <IconButton
          aria-label="Function documentation"
          onClick={(event) => {
            setAnchor(event.currentTarget);
            void load(tgt, tgtType);
          }}
        >
          <InfoOutlinedIcon />
        </IconButton>
      </Tooltip>
      <Popover
        open={Boolean(anchor)}
        anchorEl={anchor}
        onClose={() => setAnchor(null)}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
      >
        <Box sx={{ p: 2, maxWidth: 720, maxHeight: 480, overflow: 'auto' }}>{renderDocs()}</Box>
      </Popover>
    </Box>
  );
};

export default FunctionField;
