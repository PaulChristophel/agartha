import React from 'react';

import CircularProgress from '@mui/material/CircularProgress';

import useSaltCacheID from 'src/hooks/saltCache/useSaltCacheID.ts';

import { formatNested } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

interface CodeViewComponentProps {
  cacheID: string;
}

const CodeView: React.FC<CodeViewComponentProps> = ({ cacheID }) => {
  const { cacheData, isLoading, error } = useSaltCacheID(cacheID);

  if (isLoading) {
    return <CircularProgress color="success" />;
  }

  if (error) {
    return <div>Error loading data</div>;
  }

  return <SaltOutput output={formatNested(cacheData)} data={cacheData} />;
};

export default CodeView;
