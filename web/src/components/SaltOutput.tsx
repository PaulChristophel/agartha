import { dump } from 'js-yaml';
import React, { useMemo, useState } from 'react';

import Box from '@mui/material/Box';
import ToggleButton from '@mui/material/ToggleButton';
import ToggleButtonGroup from '@mui/material/ToggleButtonGroup';

import { parseAnsi } from 'src/utils/saltOutput.ts';

interface SaltOutputProps {
  /** Text with ANSI colors, as made by the formatters in saltOutput.ts. */
  output: string;
  /** The data behind the output. When given, it can also be shown as YAML. */
  data?: unknown;
  maxHeight?: number;
}

/** Shows Salt-style output on a console background. */
const SaltOutput: React.FC<SaltOutputProps> = ({ output, data, maxHeight = 1024 }) => {
  const [format, setFormat] = useState<'salt' | 'yaml'>('salt');
  const segments = useMemo(
    () => (format === 'yaml' ? [{ text: dump(data) }] : parseAnsi(output)),
    [format, output, data]
  );

  return (
    <Box sx={{ minWidth: 0 }}>
      {data !== undefined && (
        <ToggleButtonGroup
          exclusive
          size="small"
          aria-label="Output format"
          value={format}
          onChange={(_event, value: 'salt' | 'yaml' | null) => {
            if (value) setFormat(value);
          }}
          sx={{ display: 'flex', justifyContent: 'flex-end', mb: 0.5 }}
        >
          <ToggleButton value="salt" sx={{ py: 0.25 }}>
            Salt
          </ToggleButton>
          <ToggleButton value="yaml" sx={{ py: 0.25 }}>
            YAML
          </ToggleButton>
        </ToggleButtonGroup>
      )}
      <Box
        component="pre"
        sx={{
          m: 0,
          p: 2,
          borderRadius: 1,
          bgcolor: '#000',
          color: '#e5e5e5',
          fontFamily: 'monospace',
          fontSize: 14,
          maxHeight,
          overflow: 'auto',
          // Wrap like a terminal, so that long lines do not stretch the tables around them.
          whiteSpace: 'pre-wrap',
          overflowWrap: 'anywhere',
        }}
      >
        {segments.map((segment, index) => (
          <span key={index} style={{ color: 'color' in segment ? segment.color : undefined }}>
            {segment.text}
          </span>
        ))}
      </Box>
    </Box>
  );
};

export default SaltOutput;
