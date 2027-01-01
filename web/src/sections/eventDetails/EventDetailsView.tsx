import React from 'react';
import { useParams } from 'react-router-dom';

import useSaltEvent from 'src/hooks/saltEvent/useSaltEvent.ts';

import formatTime from 'src/utils/formatTime.ts';
import { formatPayload } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';
import DetailsPage from 'src/components/DetailsPage.tsx';

import { minionOf } from '../events/minionOf.ts';
import { EventTag, EventMinion } from '../events/tagLinks.tsx';

export default function EventDetailsView() {
  const { id = '' } = useParams();
  const isValid = /^[1-9]\d*$/.test(id);
  const { alterTime, eventData, masterID, tag, isLoading, error } = useSaltEvent(
    isValid ? Number(id) : 0
  );

  return (
    <DetailsPage
      title="Event details"
      isLoading={isLoading}
      error={isValid ? error : new Error(`“${id}” is not an event ID.`)}
      missing={`Event ${id} is not on record. Old events may have been deleted.`}
      details={[
        ['Event ID', id],
        ['Tag', <EventTag tag={tag} />],
        ...(minionOf(tag)
          ? [['Minion', <EventMinion tag={tag} />] as [string, React.ReactNode]]
          : []),
        ['Master', masterID],
        ['Received', formatTime(alterTime)],
      ]}
    >
      <SaltOutput name={`event-${id}`} output={formatPayload(eventData)} data={eventData} />
    </DetailsPage>
  );
}
