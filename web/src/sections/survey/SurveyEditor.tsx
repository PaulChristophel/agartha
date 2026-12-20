import React from 'react';

import Box from '@mui/material/Box';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Divider from '@mui/material/Divider';
import Checkbox from '@mui/material/Checkbox';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import FormControlLabel from '@mui/material/FormControlLabel';

import {
  isNumber,
  hasChoices,
  newQuestion,
  QUESTION_TYPES,
  type SurveyQuestion,
} from './survey.ts';

interface SurveyEditorProps {
  questions: SurveyQuestion[];
  /** Playbooks get the answers as variables; commands use {{ variable }}. */
  playbook: boolean;
  onChange: (questions: SurveyQuestion[]) => void;
}

const numberOrNull = (text: string) => (text.trim() === '' ? null : Number(text));

/** The default as the form shows it: lists one per line. */
const defaultText = (question: SurveyQuestion) => {
  if (question.default === null || question.default === undefined) return '';
  return Array.isArray(question.default)
    ? question.default.join('\n')
    : String(question.default as string | number);
};

const readDefault = (question: SurveyQuestion, text: string): unknown => {
  if (text.trim() === '') return null;
  if (isNumber(question)) return Number(text);
  if (question.type === 'multichoice') return text.split('\n').filter(Boolean);
  return text;
};

/** Edits the questions that a saved job asks when it runs. */
const SurveyEditor: React.FC<SurveyEditorProps> = ({ questions, playbook, onChange }) => {
  const change = (index: number, value: Partial<SurveyQuestion>) =>
    onChange(questions.map((question, i) => (i === index ? { ...question, ...value } : question)));
  return (
    <Stack spacing={2}>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        {playbook
          ? 'Each answer becomes a variable of the playbook. It can also fill in the target as {{ variable }}.'
          : 'Each answer replaces {{ variable }} in the target and the arguments of the command.'}{' '}
        Schedules use the answers that you give them, or else the defaults.
      </Typography>
      {questions.map((question, index) => (
        // The order of questions only changes by removing one, which remounts the rest.

        <Box key={index}>
          <Stack spacing={1.5}>
            <Stack direction="row" spacing={1}>
              <TextField
                required
                size="small"
                label="Variable"
                value={question.variable}
                onChange={(event) => change(index, { variable: event.target.value.trim() })}
                slotProps={{ htmlInput: { maxLength: 64, style: { fontFamily: 'monospace' } } }}
              />
              <TextField
                required
                size="small"
                label="Question"
                value={question.label}
                sx={{ flex: 1 }}
                onChange={(event) => change(index, { label: event.target.value })}
                slotProps={{ htmlInput: { maxLength: 255 } }}
              />
            </Stack>
            <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
              <TextField
                select
                size="small"
                label="Answer"
                value={question.type}
                onChange={(event) => {
                  const type = event.target.value as SurveyQuestion['type'];
                  const next = { ...question, type };
                  change(index, {
                    type,
                    default: null,
                    choices: hasChoices(next) ? (question.choices ?? []) : null,
                  });
                }}
              >
                {QUESTION_TYPES.map(([value, label]) => (
                  <MenuItem key={value} value={value}>
                    {label}
                  </MenuItem>
                ))}
              </TextField>
              <FormControlLabel
                control={
                  <Checkbox
                    checked={question.required}
                    onChange={(event) => change(index, { required: event.target.checked })}
                  />
                }
                label="Required"
              />
              <Box sx={{ flex: 1 }} />
              <Button
                size="small"
                color="error"
                onClick={() => onChange(questions.filter((_, i) => i !== index))}
              >
                Remove
              </Button>
            </Stack>
            {hasChoices(question) && (
              <TextField
                multiline
                required
                size="small"
                label="Choices, one per line"
                value={(question.choices ?? []).join('\n')}
                onChange={(event) => change(index, { choices: event.target.value.split('\n') })}
              />
            )}
            {!hasChoices(question) && (
              <Stack direction="row" spacing={1}>
                <TextField
                  size="small"
                  type="number"
                  label={isNumber(question) ? 'Minimum' : 'Minimum length'}
                  value={question.min ?? ''}
                  onChange={(event) => change(index, { min: numberOrNull(event.target.value) })}
                />
                <TextField
                  size="small"
                  type="number"
                  label={isNumber(question) ? 'Maximum' : 'Maximum length'}
                  value={question.max ?? ''}
                  onChange={(event) => change(index, { max: numberOrNull(event.target.value) })}
                />
              </Stack>
            )}
            <TextField
              size="small"
              multiline={question.type === 'textarea' || question.type === 'multichoice'}
              label={question.type === 'multichoice' ? 'Default, one per line' : 'Default'}
              type={isNumber(question) ? 'number' : 'text'}
              value={defaultText(question)}
              onChange={(event) =>
                change(index, { default: readDefault(question, event.target.value) })
              }
            />
            <TextField
              size="small"
              label="Help"
              value={question.help}
              onChange={(event) => change(index, { help: event.target.value })}
              slotProps={{ htmlInput: { maxLength: 1000 } }}
            />
          </Stack>
          <Divider sx={{ mt: 2 }} />
        </Box>
      ))}
      <Button
        size="small"
        sx={{ alignSelf: 'flex-start' }}
        disabled={questions.length >= 30}
        onClick={() => onChange([...questions, newQuestion()])}
      >
        Add question
      </Button>
    </Stack>
  );
};

export default SurveyEditor;
