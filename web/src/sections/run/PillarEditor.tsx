import { json } from '@codemirror/lang-json';
import { yaml } from '@codemirror/lang-yaml';
import CodeMirror from '@uiw/react-codemirror';

interface PillarEditorProps {
  value: string;
  onChange: (value: string) => void;
  minHeight?: string;
  readOnly?: boolean;
}

export default function PillarEditor({
  value,
  onChange,
  minHeight = '120px',
  readOnly = false,
}: PillarEditorProps) {
  const language = value.trim().startsWith('{') || value.trim().startsWith('[') ? json() : yaml();

  return (
    <CodeMirror
      value={value}
      minHeight={minHeight}
      readOnly={readOnly}
      extensions={[language]}
      onChange={onChange}
    />
  );
}
