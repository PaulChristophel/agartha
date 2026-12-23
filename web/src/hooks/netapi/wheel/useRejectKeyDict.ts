import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';

import { executeWheel } from 'src/api/salt.ts';
import { queryKeys } from 'src/api/queryKeys.ts';
import { apiClient as axios } from 'src/api/client.ts';

import { IResponse, IDictRequest } from '../api/modules/wheel/key.ts';

interface KeyDict {
  match: {
    minions?: string[];
    minions_denied?: string[];
    minions_pre?: string[];
    minions_rejected?: string[];
  };
  include_accepted?: boolean;
  include_denied?: boolean;
}

interface UseKeyDict {
  rejectedMinions: string[];
  isLoading: boolean;
  error: Error | null;
  /** Rejects when the keys could not be changed. */
  rejectKeys: (keyDict: KeyDict) => Promise<void>;
}

const useKeyDict = (): UseKeyDict => {
  const queryClient = useQueryClient();
  const [rejectedMinions, setAcceptedMinions] = useState<string[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<Error | null>(null);

  const rejectKeys = async (keyDict: KeyDict) => {
    setIsLoading(true);
    try {
      try {
        const { data } = await axios.post<IResponse>(
          '/api/v1/salt_keys/minion_keys/reject',
          keyDict
        );

        setAcceptedMinions(data.minions);
        setError(null);
        await queryClient.invalidateQueries({ queryKey: queryKeys.saltKeys.all() });
        return;
      } catch (dbErr) {
        console.warn('Failed to reject minion keys in salt_keys, falling back to Salt', dbErr);
      }

      const response = await executeWheel<IDictRequest, IResponse>({
        fun: 'key.reject_dict',
        match: keyDict.match,
        include_accepted: keyDict.include_accepted,
        include_denied: keyDict.include_denied,
      });

      setAcceptedMinions(response.minions);
      setError(null);
      await queryClient.invalidateQueries({ queryKey: queryKeys.saltKeys.all() });
    } catch (err) {
      setError(err as Error);
      throw err;
    } finally {
      setIsLoading(false);
    }
  };

  return {
    rejectedMinions,
    isLoading,
    error,
    rejectKeys,
  };
};

export default useKeyDict;
