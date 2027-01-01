import { dump } from 'js-yaml';
import React, { useRef, useMemo, useState, useEffect, useDeferredValue } from 'react';

import Box from '@mui/material/Box';
import Tooltip from '@mui/material/Tooltip';
import TextField from '@mui/material/TextField';
import IconButton from '@mui/material/IconButton';
import Typography from '@mui/material/Typography';
import SearchIcon from '@mui/icons-material/Search';
import ToggleButton from '@mui/material/ToggleButton';
import DownloadIcon from '@mui/icons-material/Download';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import ToggleButtonGroup from '@mui/material/ToggleButtonGroup';
import KeyboardArrowUpIcon from '@mui/icons-material/KeyboardArrowUp';
import KeyboardArrowDownIcon from '@mui/icons-material/KeyboardArrowDown';

import { parseAnsi } from 'src/utils/saltOutput.ts';
import { downloadBlob } from 'src/utils/downloadBlob.ts';
import { findText, MAX_MATCHES, withoutUnchanged } from 'src/utils/outputTools.ts';

interface SaltOutputProps {
  /** Text with ANSI colors, as made by the formatters in saltOutput.ts. */
  output: string;
  /** The data behind the output. When given, it can also be shown as YAML. */
  data?: unknown;
  maxHeight?: number;
  /** Names the downloaded file, without an extension. */
  name?: string;
}

/** Shows Salt-style output on a console background, with tools to search, copy and download it. */
const SaltOutput: React.FC<SaltOutputProps> = ({
  output,
  data,
  maxHeight = 1024,
  name = 'output',
}) => {
  const [format, setFormat] = useState<'salt' | 'yaml'>('salt');
  const [isShort, setIsShort] = useState(false);
  const [isSearching, setIsSearching] = useState(false);
  const [typed, setTyped] = useState('');
  const [current, setCurrent] = useState(0);
  const [copied, setCopied] = useState('');
  const container = useRef<HTMLPreElement>(null);
  const wanted = useDeferredValue(isSearching ? typed : '');

  const shorter = useMemo(() => withoutUnchanged(output), [output]);
  const segments = useMemo(
    () => (format === 'yaml' ? [{ text: dump(data) }] : parseAnsi(isShort ? shorter : output)),
    [format, output, shorter, isShort, data]
  );
  const found = useMemo(() => findText(segments, wanted), [segments, wanted]);
  // Fewer matches may be left than when the current one was chosen.
  const shown = found.count > 0 ? current % found.count : 0;

  useEffect(() => {
    const box = container.current;
    const match = box?.querySelector<HTMLElement>(`[data-match="${shown}"]`);
    // Only the output scrolls, since the page would jump with scrollIntoView.
    if (box && match) box.scrollTop = match.offsetTop - box.clientHeight / 2;
  }, [found, shown]);

  const step = (by: number) => {
    if (found.count > 0) setCurrent((shown + by + found.count) % found.count);
  };
  const text = () => segments.map((segment) => segment.text).join('');
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text());
      setCopied('Copied');
    } catch {
      // Browsers only allow it on pages that they consider secure.
      setCopied('Couldn’t copy. Download it instead.');
    }
  };

  return (
    <Box sx={{ minWidth: 0 }}>
      <Box
        sx={{
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'flex-end',
          gap: 0.5,
          mb: 0.5,
        }}
      >
        {isSearching && (
          <>
            <TextField
              autoFocus
              size="small"
              variant="standard"
              placeholder="Search the output"
              value={typed}
              onChange={(event) => {
                setTyped(event.target.value);
                setCurrent(0);
              }}
              onKeyDown={(event) => {
                if (event.key === 'Enter') step(event.shiftKey ? -1 : 1);
                if (event.key === 'Escape') setIsSearching(false);
              }}
              slotProps={{ htmlInput: { 'aria-label': 'Search the output' } }}
            />
            {wanted && (
              <Typography variant="body2" role="status" sx={{ color: 'text.secondary' }}>
                {found.count === 0
                  ? 'No matches'
                  : `${shown + 1} of ${found.count}${found.count === MAX_MATCHES ? '+' : ''}`}
              </Typography>
            )}
            <IconButton
              size="small"
              aria-label="Previous match"
              disabled={found.count === 0}
              onClick={() => step(-1)}
            >
              <KeyboardArrowUpIcon fontSize="small" />
            </IconButton>
            <IconButton
              size="small"
              aria-label="Next match"
              disabled={found.count === 0}
              onClick={() => step(1)}
            >
              <KeyboardArrowDownIcon fontSize="small" />
            </IconButton>
          </>
        )}
        <Tooltip title="Search">
          <IconButton
            size="small"
            aria-label="Search"
            aria-pressed={isSearching}
            onClick={() => setIsSearching(!isSearching)}
          >
            <SearchIcon fontSize="small" />
          </IconButton>
        </Tooltip>
        <Tooltip title={copied || 'Copy'} onClose={() => setCopied('')}>
          <IconButton size="small" aria-label="Copy" onClick={() => void copy()}>
            <ContentCopyIcon fontSize="small" />
          </IconButton>
        </Tooltip>
        <Tooltip title="Download">
          <IconButton
            size="small"
            aria-label="Download"
            onClick={() =>
              downloadBlob(
                new Blob([text()], { type: 'text/plain;charset=utf-8' }),
                `${name.replace(/[^\w.-]+/g, '_')}.${format === 'yaml' ? 'yaml' : 'txt'}`
              )
            }
          >
            <DownloadIcon fontSize="small" />
          </IconButton>
        </Tooltip>
        {format === 'salt' && shorter !== output && (
          <ToggleButton
            size="small"
            value="short"
            selected={isShort}
            onChange={() => setIsShort(!isShort)}
            sx={{ py: 0.25 }}
          >
            Failed and changed only
          </ToggleButton>
        )}
        {data !== undefined && (
          <ToggleButtonGroup
            exclusive
            size="small"
            aria-label="Output format"
            value={format}
            onChange={(_event, value: 'salt' | 'yaml' | null) => {
              if (value) setFormat(value);
            }}
          >
            <ToggleButton value="salt" sx={{ py: 0.25 }}>
              Salt
            </ToggleButton>
            <ToggleButton value="yaml" sx={{ py: 0.25 }}>
              YAML
            </ToggleButton>
          </ToggleButtonGroup>
        )}
      </Box>
      <Box
        component="pre"
        ref={container}
        sx={{
          // The place of a match is measured from here.
          position: 'relative',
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
        {found.segments.map((segment, index) =>
          segment.match === undefined ? (
            <span key={index} style={{ color: segment.color }}>
              {segment.text}
            </span>
          ) : (
            <mark
              key={index}
              data-match={segment.match}
              style={{ background: segment.match === shown ? '#ff9632' : '#ffe066', color: '#000' }}
            >
              {segment.text}
            </mark>
          )
        )}
      </Box>
    </Box>
  );
};

export default SaltOutput;
