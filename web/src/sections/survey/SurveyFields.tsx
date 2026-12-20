import React from 'react';

import Stack from '@mui/material/Stack';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';

import { isNumber, hasChoices, type Answers, type SurveyQuestion } from './survey.ts';

interface SurveyFieldsProps {
  questions: SurveyQuestion[];
  answers: Answers;
  onChange: (answers: Answers) => void;
}

/** Asks the questions of a survey. */
const SurveyFields: React.FC<SurveyFieldsProps> = ({ questions, answers, onChange }) => (
  <Stack spacing={2}>
    {questions.map((question) => {
      const value = answers[question.variable];
      const set = (answer: unknown) => onChange({ ...answers, [question.variable]: answer });
      const common = {
        label: question.label,
        required: question.required,
        helperText: question.help || undefined,
      };
      if (hasChoices(question)) {
        const multiple = question.type === 'multichoice';
        return (
          <TextField
            key={question.variable}
            select
            {...common}
            value={value ?? (multiple ? [] : '')}
            onChange={(event) => set(event.target.value)}
            slotProps={{ select: { multiple } }}
          >
            {(question.choices ?? []).map((choice) => (
              <MenuItem key={choice} value={choice}>
                {choice}
              </MenuItem>
            ))}
          </TextField>
        );
      }
      if (isNumber(question)) {
        return (
          <TextField
            key={question.variable}
            {...common}
            type="number"
            value={value ?? ''}
            onChange={(event) => set(event.target.value === '' ? null : Number(event.target.value))}
            slotProps={{
              htmlInput: {
                min: question.min ?? undefined,
                max: question.max ?? undefined,
                step: question.type === 'integer' ? 1 : 'any',
              },
            }}
          />
        );
      }
      return (
        <TextField
          key={question.variable}
          {...common}
          multiline={question.type === 'textarea'}
          minRows={question.type === 'textarea' ? 3 : undefined}
          value={value ?? ''}
          onChange={(event) => set(event.target.value)}
          slotProps={{
            htmlInput: {
              minLength: question.min ?? undefined,
              maxLength: question.max ?? undefined,
            },
          }}
        />
      );
    })}
  </Stack>
);

export default SurveyFields;
