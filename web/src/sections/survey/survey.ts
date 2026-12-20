/** A question that a saved job asks when it runs. The server checks the answers again. */
export interface SurveyQuestion {
  variable: string;
  label: string;
  help: string;
  type: 'text' | 'textarea' | 'integer' | 'float' | 'choice' | 'multichoice';
  required: boolean;
  default: unknown;
  choices: string[] | null;
  min: number | null;
  max: number | null;
}

export type Answers = Record<string, unknown>;

export const QUESTION_TYPES: [SurveyQuestion['type'], string][] = [
  ['text', 'Text'],
  ['textarea', 'Several lines of text'],
  ['integer', 'Whole number'],
  ['float', 'Number'],
  ['choice', 'One of a list'],
  ['multichoice', 'Several of a list'],
];

export const newQuestion = (): SurveyQuestion => ({
  variable: '',
  label: '',
  help: '',
  type: 'text',
  required: false,
  default: null,
  choices: null,
  min: null,
  max: null,
});

export const hasChoices = ({ type }: SurveyQuestion) => type === 'choice' || type === 'multichoice';
export const isNumber = ({ type }: SurveyQuestion) => type === 'integer' || type === 'float';

/** The answers that the form starts with: the stored ones, or else the defaults. */
export const initialAnswers = (questions: SurveyQuestion[], stored: Answers = {}): Answers =>
  Object.fromEntries(
    questions.map((question) => [
      question.variable,
      stored[question.variable] ??
        question.default ??
        (question.type === 'multichoice' ? [] : isNumber(question) ? null : ''),
    ])
  );

/** Whether something is answered, counting an empty list or text as unanswered. */
const isAnswered = (value: unknown) =>
  value !== null &&
  value !== undefined &&
  value !== '' &&
  !(Array.isArray(value) && value.length === 0);

/** The first question that still needs an answer, or null. */
export const missingAnswer = (questions: SurveyQuestion[], answers: Answers) =>
  questions.find((question) => question.required && !isAnswered(answers[question.variable])) ??
  null;

/** Leaves out what wasn't answered, so that the server uses the defaults. */
export const answered = (answers: Answers): Answers =>
  Object.fromEntries(Object.entries(answers).filter(([, value]) => isAnswered(value)));
