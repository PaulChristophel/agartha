import { useNavigate } from 'react-router-dom';
import { useRef, useState, useEffect } from 'react';

import TextField from '@mui/material/TextField';
import SearchIcon from '@mui/icons-material/Search';
import Autocomplete from '@mui/material/Autocomplete';
import InputAdornment from '@mui/material/InputAdornment';

import useDebounce from 'src/hooks/useDebounce.ts';
import useMinionSearch from 'src/hooks/saltMinion/useMinionSearch.ts';

import useNavConfig from '../useNavConfig';

interface Option {
  group: string;
  label: string;
  to: string;
}

/** How many digits a job ID has. */
const JID_LENGTH = 20;

/** Dates such as 2026 start all IDs of a year, so fewer digits are more likely part of a name. */
const MIN_JID = 6;

function jobOptions(text: string): Option[] {
  if (!/^\d+$/.test(text) || text.length < MIN_JID || text.length > JID_LENGTH) return [];
  const group = 'Jobs';
  return text.length === JID_LENGTH
    ? [
        { group, label: `Job ${text}`, to: `/job/${text}` },
        { group, label: `Returns of job ${text}`, to: `/returns?jid=${text}` },
      ]
    : [{ group, label: `Jobs that start with ${text}`, to: `/jobs?filter=${text}` }];
}

const isTyping = (target: EventTarget | null) =>
  target instanceof HTMLElement &&
  (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName));

/** Opens a minion, job or page by its name from anywhere. The / key goes to it. */
export default function QuickSearch() {
  const navigate = useNavigate();
  const input = useRef<HTMLInputElement>(null);
  const [typed, setTyped] = useState('');
  const text = typed.trim();
  const wanted = useDebounce(text, 300);
  const search = useMinionSearch(wanted);
  const pages = useNavConfig().flatMap((item) => (item.type === 'divider' ? [] : [item]));

  useEffect(() => {
    const focus = (event: KeyboardEvent) => {
      if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey) return;
      if (isTyping(event.target)) return;
      event.preventDefault();
      input.current?.focus();
    };
    window.addEventListener('keydown', focus);
    return () => window.removeEventListener('keydown', focus);
  }, []);

  // Enter opens the first option, which must not be a result of what was typed before.
  const isLoading = text !== wanted || search.isLoading;
  const minions = isLoading ? [] : search.minions;
  const options: Option[] = text
    ? [
        ...jobOptions(text),
        ...minions.map((id) => ({
          group: 'Minions',
          label: id,
          to: `/minion/${encodeURIComponent(id)}`,
        })),
        ...(search.count > minions.length && minions.length > 0
          ? [
              {
                group: 'Minions',
                label: `All ${search.count.toLocaleString()} minions with “${text}”`,
                to: `/minions?minion_id=${encodeURIComponent(`*${text}`)}`,
              },
            ]
          : []),
        ...pages
          .filter((page) => page.title.toLowerCase().includes(text.toLowerCase()))
          .map((page) => ({
            group: 'Pages',
            label: page.title.charAt(0).toUpperCase() + page.title.slice(1),
            to: page.path,
          })),
      ]
    : [];

  return (
    <Autocomplete<Option, false, false, false>
      size="small"
      sx={{ width: 1, maxWidth: 420 }}
      options={options}
      groupBy={(option) => option.group}
      getOptionKey={(option) => option.to}
      // The server and the code above already filtered them.
      filterOptions={(all) => all}
      value={null}
      inputValue={typed}
      onInputChange={(_event, value, reason) => {
        if (reason !== 'blur') setTyped(value);
      }}
      onChange={(_event, option) => {
        if (!option) return;
        setTyped('');
        input.current?.blur();
        void navigate(option.to);
      }}
      autoHighlight
      forcePopupIcon={false}
      loading={isLoading}
      loadingText="Searching..."
      noOptionsText={
        !text
          ? 'Type part of a minion name, a job ID or a page.'
          : search.error
            ? 'Couldn’t search the minions.'
            : 'Nothing found.'
      }
      renderInput={(params) => (
        <TextField
          {...params}
          inputRef={input}
          placeholder="Search minions, jobs and pages"
          slotProps={{
            ...params.slotProps,
            htmlInput: { ...params.slotProps.htmlInput, 'aria-label': 'Search' },
            input: {
              ...params.slotProps.input,
              startAdornment: (
                <InputAdornment position="start">
                  <SearchIcon fontSize="small" />
                </InputAdornment>
              ),
            },
          }}
        />
      )}
    />
  );
}
