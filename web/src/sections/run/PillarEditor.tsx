import { json } from '@codemirror/lang-json';
import { yaml } from '@codemirror/lang-yaml';
import CodeMirror from '@uiw/react-codemirror';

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
  const language = value.trim().startsWith('{') || value.trim().startsWith('[') ? json() : yaml();

  return (
    <CodeMirror
      value={value}
      minHeight={minHeight}
      readOnly={readOnly}
      extensions={plain ? [] : [language]}
      onChange={onChange}
    />
  );
}
