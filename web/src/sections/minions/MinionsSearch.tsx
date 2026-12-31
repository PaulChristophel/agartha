import React, { useRef, useState, useEffect } from 'react';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import TextField from '@mui/material/TextField';
import Autocomplete from '@mui/material/Autocomplete';
import RefreshIcon from '@mui/icons-material/Refresh';

import useDebounce from 'src/hooks/useDebounce.ts';
import useRefreshKeys from 'src/hooks/saltMinion/useRefreshKeys.ts';
import useFetchGrainsKeys from 'src/hooks/saltMinion/useFetchGrainsKeys.ts';
import useFetchPillarKeys from 'src/hooks/saltMinion/useFetchPillarKeys.ts';

import { useSaltAccess } from 'src/api/saltAccess.ts';

import FilterTypeaheadSelect, {
  type FilterTypeaheadOption,
} from 'src/components/FilterTypeaheadSelect.tsx';

type MinionFilterOperator = 'eq' | 'not' | 'like' | 'not_like';
type MinionFilterType = 'string' | 'int' | 'float' | 'bool' | 'array' | 'null';

const filterOperatorOptions: FilterTypeaheadOption<MinionFilterOperator>[] = [
  { value: 'eq', label: 'Equals' },
  { value: 'not', label: 'Not Equals' },
  { value: 'like', label: 'Like' },
  { value: 'not_like', label: 'Not Like' },
];
const filterTypeOptions: FilterTypeaheadOption<MinionFilterType>[] = [
  { value: 'string', label: 'string' },
  { value: 'int', label: 'int', keywords: 'integer' },
  { value: 'float', label: 'float', keywords: 'number decimal' },
  { value: 'bool', label: 'bool', keywords: 'boolean' },
  { value: 'array', label: 'array' },
  { value: 'null', label: 'null' },
];

/** Commas separate the filters, in the address as well as in the API. */
const hasComma = (value: string) => value.includes(',');

interface MinionsSearchProps {
  minionID: string;
  setMinionID: (value: string) => void;
  since: string;
  setSince: (value: string) => void;
  until: string;
  setUntil: (value: string) => void;
  grainKeys: string[];
  setGrainKeys: (value: string[]) => void;
  grainFilters: string[];
  setGrainFilters: (value: string[]) => void;
  pillarKeys: string[];
  setPillarKeys: (value: string[]) => void;
  pillarFilters: string[];
  setPillarFilters: (value: string[]) => void;
}

const MinionsSearch: React.FC<MinionsSearchProps> = ({
  minionID,
  setMinionID,
  since,
  setSince,
  until,
  setUntil,
  grainKeys,
  setGrainKeys,
  grainFilters,
  setGrainFilters,
  pillarKeys,
  setPillarKeys,
  pillarFilters,
  setPillarFilters,
}) => {
  const [grainInputValue, setGrainInputValue] = useState('');
  const [grainPage, setGrainPage] = useState(1);
  const [allGrainsKeys, setAllGrainsKeys] = useState<string[]>([]);
  const [hasMoreGrains, setHasMoreGrains] = useState(true);
  const [pillarInputValue, setPillarInputValue] = useState('');
  const [pillarPage, setPillarPage] = useState(1);
  const [allPillarKeys, setAllPillarKeys] = useState<string[]>([]);
  const [hasMorePillars, setHasMorePillars] = useState(true);
  const [grainFilterPath, setGrainFilterPath] = useState('');
  const [grainFilterValue, setGrainFilterValue] = useState('');
  const [grainFilterType, setGrainFilterType] = useState<MinionFilterType>('string');
  const [grainFilterOperator, setGrainFilterOperator] = useState<MinionFilterOperator>('eq');
  const [pillarFilterPath, setPillarFilterPath] = useState('');
  const [pillarFilterValue, setPillarFilterValue] = useState('');
  const [pillarFilterType, setPillarFilterType] = useState<MinionFilterType>('string');
  const [pillarFilterOperator, setPillarFilterOperator] = useState<MinionFilterOperator>('eq');
  const debouncedGrainInputValue = useDebounce(grainInputValue, 500);
  const debouncedPillarInputValue = useDebounce(pillarInputValue, 500);
  const autoRefreshAttempted = useRef(false);
  const { isRefreshing, error: refreshError, message, revision, refreshKeys } = useRefreshKeys();

  const {
    grainsKeys,
    loading: grainsLoading,
    error: grainsError,
    isEmpty: grainsEmpty,
  } = useFetchGrainsKeys(debouncedGrainInputValue, grainPage, revision);
  const {
    pillarKeys: fetchedPillarKeys,
    loading: pillarsLoading,
    error: pillarsError,
    isEmpty: pillarsEmpty,
  } = useFetchPillarKeys(debouncedPillarInputValue, pillarPage, revision);
  const access = useSaltAccess();
  // Refreshing can't find keys that Salt doesn't let the user read.
  const pillarKeysMissing = pillarsEmpty && Boolean(access?.all_pillar);

  useEffect(() => {
    const initialListsLoaded =
      !grainsLoading &&
      !pillarsLoading &&
      grainPage === 1 &&
      pillarPage === 1 &&
      debouncedGrainInputValue === '' &&
      debouncedPillarInputValue === '';

    if (initialListsLoaded && (grainsEmpty || pillarKeysMissing) && !autoRefreshAttempted.current) {
      autoRefreshAttempted.current = true;
      void refreshKeys();
    }
  }, [
    debouncedGrainInputValue,
    debouncedPillarInputValue,
    grainPage,
    grainsEmpty,
    grainsLoading,
    pillarKeysMissing,
    pillarPage,
    pillarsLoading,
    refreshKeys,
  ]);

  useEffect(() => {
    if (grainPage === 1) {
      setAllGrainsKeys(grainsKeys);
    } else {
      setAllGrainsKeys((prev) => [...prev, ...grainsKeys]);
    }
    setHasMoreGrains(grainsKeys.length > 0);
  }, [grainsKeys, grainPage]);

  useEffect(() => {
    if (pillarPage === 1) {
      setAllPillarKeys(fetchedPillarKeys);
    } else {
      setAllPillarKeys((prev) => [...prev, ...fetchedPillarKeys]);
    }
    setHasMorePillars(fetchedPillarKeys.length > 0);
  }, [fetchedPillarKeys, pillarPage]);

  useEffect(() => {
    if (
      (grainFilterOperator === 'like' || grainFilterOperator === 'not_like') &&
      grainFilterType !== 'string'
    ) {
      setGrainFilterType('string');
    }
  }, [grainFilterOperator, grainFilterType]);

  useEffect(() => {
    if (
      (pillarFilterOperator === 'like' || pillarFilterOperator === 'not_like') &&
      pillarFilterType !== 'string'
    ) {
      setPillarFilterType('string');
    }
  }, [pillarFilterOperator, pillarFilterType]);

  const handleMinionIDChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setMinionID(e.target.value);
  };

  const handleSinceChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setSince(e.target.value);
  };

  const handleUntilChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setUntil(e.target.value);
  };

  const handleGrainKeyChange = (_event: React.ChangeEvent<unknown>, newValue: string[]) => {
    setGrainKeys(newValue);
  };

  const handlePillarKeyChange = (_event: React.ChangeEvent<unknown>, newValue: string[]) => {
    setPillarKeys(newValue);
  };

  const handleGrainsScroll = (event: React.SyntheticEvent) => {
    const listboxNode = event.currentTarget;
    if (listboxNode.scrollTop + listboxNode.clientHeight >= listboxNode.scrollHeight - 1) {
      if (!grainsLoading && hasMoreGrains) {
        setGrainPage((prevPage) => prevPage + 1);
      }
    }
  };

  const handlePillarsScroll = (event: React.SyntheticEvent) => {
    const listboxNode = event.currentTarget;
    if (listboxNode.scrollTop + listboxNode.clientHeight >= listboxNode.scrollHeight - 1) {
      if (!pillarsLoading && hasMorePillars) {
        setPillarPage((prevPage) => prevPage + 1);
      }
    }
  };

  const handleAddGrainFilter = () => {
    if (!grainFilterPath.trim() || !grainFilterValue.trim() || hasComma(grainFilterValue)) {
      return;
    }

    const normalizedPath = grainFilterPath.trim();
    const operatorSuffix = grainFilterOperator === 'eq' ? '' : `::${grainFilterOperator}`;
    const newFilter = `${normalizedPath}:${grainFilterValue.trim()}::${grainFilterType}${operatorSuffix}`;
    if (!grainFilters.includes(newFilter)) setGrainFilters([...grainFilters, newFilter]);
    setGrainFilterValue('');
    setGrainFilterPath('');
  };

  const handleRemoveFilter = (targetFilter: string) => {
    setGrainFilters(grainFilters.filter((filter) => filter !== targetFilter));
  };

  const handleAddPillarFilter = () => {
    if (!pillarFilterPath.trim() || !pillarFilterValue.trim() || hasComma(pillarFilterValue)) {
      return;
    }

    const normalizedPath = pillarFilterPath.trim();
    const operatorSuffix = pillarFilterOperator === 'eq' ? '' : `::${pillarFilterOperator}`;
    const newFilter = `${normalizedPath}:${pillarFilterValue.trim()}::${pillarFilterType}${operatorSuffix}`;
    if (!pillarFilters.includes(newFilter)) setPillarFilters([...pillarFilters, newFilter]);
    setPillarFilterValue('');
    setPillarFilterPath('');
  };

  const handleRemovePillarFilter = (targetFilter: string) => {
    setPillarFilters(pillarFilters.filter((filter) => filter !== targetFilter));
  };

  const grainValuePlaceholder =
    grainFilterOperator === 'like' || grainFilterOperator === 'not_like'
      ? 'Use % wildcards'
      : 'e.g. RedHat';
  const pillarValuePlaceholder =
    pillarFilterOperator === 'like' || pillarFilterOperator === 'not_like'
      ? 'Use % wildcards'
      : 'e.g. web';

  return (
    <Box
      sx={{
        display: 'flex',
        flexWrap: 'wrap',
        alignItems: 'center',
        padding: 2,
        bgcolor: 'background.paper',
        borderRadius: 1,
        boxShadow: 1,
        mb: 2,
        columnGap: 2,
        rowGap: 2,
      }}
    >
      <TextField
        label="Minion ID"
        value={minionID}
        onChange={handleMinionIDChange}
        sx={{ flex: '1 1 200px' }}
      />
      <Autocomplete
        multiple
        freeSolo
        options={allGrainsKeys}
        loading={grainsLoading}
        value={grainKeys}
        inputValue={grainInputValue}
        sx={{ flex: '2 1 320px' }}
        onInputChange={(_event, newInputValue) => {
          setGrainInputValue(newInputValue);
          setAllGrainsKeys([]); // Reset the list of options
          setGrainPage(1); // Reset page when input changes
        }}
        onChange={handleGrainKeyChange}
        renderValue={(value: string[], getItemProps) =>
          value.map((option: string, index: number) => (
            <Chip variant="outlined" label={option} {...getItemProps({ index })} key={option} />
          ))
        }
        renderInput={(params) => (
          <TextField
            {...params}
            label="SELECT Grain"
            error={Boolean(grainsError) && !hasMoreGrains}
            helperText={Boolean(grainsError) && !hasMoreGrains ? 'Failed to load grains keys' : ''}
            slotProps={{
              ...params.slotProps,

              inputLabel: {
                shrink: true,
              },
            }}
          />
        )}
        slotProps={{
          listbox: {
            onScroll: handleGrainsScroll,
          },
        }}
      />
      <Autocomplete
        multiple
        freeSolo
        options={allPillarKeys}
        loading={pillarsLoading}
        value={pillarKeys}
        inputValue={pillarInputValue}
        sx={{ flex: '2 1 320px' }}
        onInputChange={(_event, newInputValue) => {
          setPillarInputValue(newInputValue);
          setAllPillarKeys([]);
          setPillarPage(1);
        }}
        onChange={handlePillarKeyChange}
        renderValue={(value: string[], getItemProps) =>
          value.map((option: string, index: number) => (
            <Chip variant="outlined" label={option} {...getItemProps({ index })} key={option} />
          ))
        }
        renderInput={(params) => (
          <TextField
            {...params}
            label="SELECT Pillar"
            error={Boolean(pillarsError) && !hasMorePillars}
            helperText={
              Boolean(pillarsError) && !hasMorePillars
                ? 'Failed to load pillar keys'
                : access && !access.all_pillar
                  ? 'Only lists pillar that Salt lets you read'
                  : ''
            }
            slotProps={{
              ...params.slotProps,

              inputLabel: {
                shrink: true,
              },
            }}
          />
        )}
        slotProps={{
          listbox: {
            onScroll: handlePillarsScroll,
          },
        }}
      />
      <Box
        sx={{
          display: 'flex',
          flexDirection: 'column',
          flex: '1 1 100%',
          minWidth: 320,
        }}
      >
        <Box
          sx={{
            display: 'flex',
            gap: 1,
            mb: 1,
          }}
        >
          <Autocomplete
            freeSolo
            options={allGrainsKeys}
            value={grainFilterPath}
            inputValue={grainFilterPath}
            onInputChange={(_event, newInputValue) => {
              setGrainFilterPath(newInputValue);
            }}
            onChange={(_event, newValue) => {
              setGrainFilterPath(newValue || '');
            }}
            sx={{ flex: 1 }}
            renderInput={(params) => (
              <TextField
                {...params}
                label="WHERE Grain"
                placeholder="e.g. system:os"
                slotProps={{
                  ...params.slotProps,

                  inputLabel: {
                    shrink: true,
                  },
                }}
              />
            )}
          />
          <FilterTypeaheadSelect
            label="Operator"
            value={grainFilterOperator}
            options={filterOperatorOptions}
            onChange={setGrainFilterOperator}
            shrinkLabel
            sx={{ width: 160 }}
          />
          <TextField
            label="Value"
            value={grainFilterValue}
            onChange={(e) => setGrainFilterValue(e.target.value)}
            placeholder={grainValuePlaceholder}
            error={hasComma(grainFilterValue)}
            helperText={hasComma(grainFilterValue) ? 'Values can’t contain commas' : ''}
            sx={{ flex: 1 }}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                handleAddGrainFilter();
              }
            }}
            slotProps={{
              inputLabel: {
                shrink: true,
              },
            }}
          />
          <FilterTypeaheadSelect
            label="Type"
            value={grainFilterType}
            options={filterTypeOptions}
            onChange={setGrainFilterType}
            shrinkLabel
            sx={{ width: 120 }}
          />
          <Button variant="outlined" onClick={handleAddGrainFilter} sx={{ whiteSpace: 'nowrap' }}>
            Add
          </Button>
        </Box>
        <Box
          sx={{
            display: 'flex',
            flexWrap: 'wrap',
            gap: 1,
          }}
        >
          {grainFilters.map((filter) => (
            <Chip key={filter} label={filter} onDelete={() => handleRemoveFilter(filter)} />
          ))}
        </Box>
      </Box>
      <Box
        sx={{
          display: 'flex',
          flexDirection: 'column',
          flex: '1 1 100%',
          minWidth: 320,
        }}
      >
        <Box
          sx={{
            display: 'flex',
            gap: 1,
            mb: 1,
          }}
        >
          <Autocomplete
            freeSolo
            options={allPillarKeys}
            value={pillarFilterPath}
            inputValue={pillarFilterPath}
            onInputChange={(_event, newInputValue) => {
              setPillarFilterPath(newInputValue);
            }}
            onChange={(_event, newValue) => {
              setPillarFilterPath(newValue || '');
            }}
            sx={{ flex: 1 }}
            renderInput={(params) => (
              <TextField
                {...params}
                label="WHERE Pillar"
                placeholder="e.g. role"
                slotProps={{
                  ...params.slotProps,

                  inputLabel: {
                    shrink: true,
                  },
                }}
              />
            )}
          />
          <FilterTypeaheadSelect
            label="Operator"
            value={pillarFilterOperator}
            options={filterOperatorOptions}
            onChange={setPillarFilterOperator}
            shrinkLabel
            sx={{ width: 160 }}
          />
          <TextField
            label="Value"
            value={pillarFilterValue}
            onChange={(e) => setPillarFilterValue(e.target.value)}
            placeholder={pillarValuePlaceholder}
            error={hasComma(pillarFilterValue)}
            helperText={hasComma(pillarFilterValue) ? 'Values can’t contain commas' : ''}
            sx={{ flex: 1 }}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                handleAddPillarFilter();
              }
            }}
            slotProps={{
              inputLabel: {
                shrink: true,
              },
            }}
          />
          <FilterTypeaheadSelect
            label="Type"
            value={pillarFilterType}
            options={filterTypeOptions}
            onChange={setPillarFilterType}
            shrinkLabel
            sx={{ width: 120 }}
          />
          <Button variant="outlined" onClick={handleAddPillarFilter} sx={{ whiteSpace: 'nowrap' }}>
            Add
          </Button>
        </Box>
        <Box
          sx={{
            display: 'flex',
            flexWrap: 'wrap',
            gap: 1,
          }}
        >
          {pillarFilters.map((filter) => (
            <Chip key={filter} label={filter} onDelete={() => handleRemovePillarFilter(filter)} />
          ))}
        </Box>
      </Box>
      <TextField
        label="From"
        type="datetime-local"
        value={since}
        onChange={handleSinceChange}
        sx={{ flex: '1 1 200px' }}
        slotProps={{
          inputLabel: {
            shrink: true,
          },
        }}
      />
      <TextField
        label="To"
        type="datetime-local"
        value={until}
        onChange={handleUntilChange}
        sx={{ flex: '1 1 200px' }}
        slotProps={{
          inputLabel: {
            shrink: true,
          },
        }}
      />
      <Button
        variant="outlined"
        startIcon={<RefreshIcon />}
        disabled={isRefreshing}
        onClick={() => void refreshKeys()}
        sx={{ flex: '0 0 auto', whiteSpace: 'nowrap' }}
      >
        {isRefreshing ? 'Refreshing lists...' : 'Refresh dropdown lists'}
      </Button>
      {(message || refreshError) && (
        <Alert
          severity={refreshError ? 'error' : isRefreshing ? 'info' : 'success'}
          sx={{ flex: '1 1 100%' }}
        >
          {refreshError || message}
        </Alert>
      )}
    </Box>
  );
};

export default MinionsSearch;
