import React from 'react';

import { formatNested } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

interface DataViewerComponentProps {
  data: unknown;
}

const DataViewer: React.FC<DataViewerComponentProps> = ({ data }) => (
  <SaltOutput output={formatNested(data)} data={data} />
);

export default DataViewer;
