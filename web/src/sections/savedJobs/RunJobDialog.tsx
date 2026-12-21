import React, { useState } from 'react';
import { useMutation } from '@tanstack/react-query';

import Alert from '@mui/material/Alert';
import Typography from '@mui/material/Typography';

import type { SavedJob } from 'src/hooks/savedJobs/useSavedJobs.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { apiClient } from 'src/api/client.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import type { RunCommand } from '../run/command.ts';
import SurveyFields from '../survey/SurveyFields.tsx';
import { answered, type Answers, missingAnswer, initialAnswers } from '../survey/survey.ts';

interface RunJobDialogProps {
  job: SavedJob;
  /** Describes what runs. */
  children: React.ReactNode;
  onRunCommand: (command: RunCommand) => void;
  /** Runs a playbook or a rollout, which the server starts itself. */
  onStart: (answers: Answers) => void;
  onClose: () => void;
}

/** Asks for the answers to the survey of a saved job, if it has one, and runs it. */
const RunJobDialog: React.FC<RunJobDialogProps> = ({
  job,
  children,
  onRunCommand,
  onStart,
  onClose,
}) => {
  const questions = job.survey ?? [];
  const [answers, setAnswers] = useState(() => initialAnswers(questions));
  // The server fills the answers into a command, so that it does so as for schedules and API calls.
  const resolve = useMutation({
    mutationFn: async (given: Answers) =>
      (
        await apiClient.post<{ command: RunCommand }>(`/api/v1/saved_jobs/${job.id}/resolve`, {
          answers: given,
        })
      ).data.command,
  });
  const missing = missingAnswer(questions, answers);

  const confirm = () => {
    const given = answered(answers);
    if (job.playbook || job.steps?.length) {
      onStart(given);
      onClose();
    } else if (questions.length === 0) {
      onRunCommand(job.command);
      onClose();
    } else {
      resolve.mutate(given, {
        onSuccess: (command) => {
          onRunCommand(command);
          onClose();
        },
      });
    }
  };

  return (
    <ConfirmDialog
      title={`Run ${job.name}?`}
      action="Run"
      disabled={missing !== null || resolve.isPending}
      onClose={onClose}
      onConfirm={confirm}
    >
      {children}
      {questions.length > 0 && (
        <>
          <Typography variant="subtitle2" sx={{ mt: 2, mb: 1.5 }}>
            Answers
          </Typography>
          <SurveyFields questions={questions} answers={answers} onChange={setAnswers} />
        </>
      )}
      {resolve.error && (
        <Alert severity="error" sx={{ mt: 2 }}>
          {errorMessage(resolve.error)}
        </Alert>
      )}
    </ConfirmDialog>
  );
};

export default RunJobDialog;
