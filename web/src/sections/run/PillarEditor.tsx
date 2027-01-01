import { json } from '@codemirror/lang-json';
import { yaml } from '@codemirror/lang-yaml';
import CodeMirror from '@uiw/react-codemirror';

import { useTheme } from '@mui/material/styles';

interface PillarEditorProps {
  value: string;
  onChange: (value: string) => void;
  minHeight?: string;
  readOnly?: boolean;
  /** Turns off highlighting, for files that are neither YAML nor JSON. */
  plain?: boolean;
}

export default function PillarEditor({
  value,
  onChange,
  minHeight = '120px',
  readOnly = false,
  plain = false,
}: PillarEditorProps) {
  const { mode } = useTheme().palette;
  // YAML can start with a template.
  const language = /^\s*(\{(?![{%#])|\[)/.test(value) ? json() : yaml();

  return (
    <CodeMirror
      value={value}
      theme={mode}
      minHeight={minHeight}
      readOnly={readOnly}
      extensions={plain ? [] : [language]}
      onChange={onChange}
    />
  );
}
