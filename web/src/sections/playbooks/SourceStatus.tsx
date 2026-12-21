import React from 'react';

import {
  usePlaybookSource,
  type PlaybookDetail,
  type PlaybookSource,
} from 'src/hooks/playbooks/usePlaybooks.ts';

import SourceStatus from '../git/SourceStatus.tsx';

interface PlaybookSourceStatusProps {
  id: number;
  source: PlaybookSource;
  editable: boolean;
  disabled: boolean;
  /** Asks for another repository. */
  onChange: () => void;
  onDone: (playbook: PlaybookDetail) => void;
}

/** Shows the Git repository that a playbook follows. */
const PlaybookSourceStatus: React.FC<PlaybookSourceStatusProps> = ({
  id,
  source,
  editable,
  disabled,
  onChange,
  onDone,
}) => {
  const change = usePlaybookSource();
  const run = (next: 'sync' | null) => change.mutate({ id, source: next }, { onSuccess: onDone });
  return (
    <SourceStatus
      source={source}
      part={source.folder && `folder ${source.folder}`}
      effect="New commits become new versions on their own."
      kept="The playbook keeps its contents and versions, and can be edited here again."
      editable={editable}
      disabled={disabled}
      pending={change.isPending}
      failure={change.error}
      onSync={() => run('sync')}
      onStop={() => run(null)}
      onChange={onChange}
    />
  );
};

export default PlaybookSourceStatus;
