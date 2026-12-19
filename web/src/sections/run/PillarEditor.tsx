import { json } from '@codemirror/lang-json';
import { yaml } from '@codemirror/lang-yaml';
import CodeMirror from '@uiw/react-codemirror';

interface PillarEditorProps {
  value: string;
  onChange: (value: string) => void;
}

export default function PillarEditor({ value, onChange }: PillarEditorProps) {
  const language = value.trim().startsWith('{') || value.trim().startsWith('[') ? json() : yaml();

  return <CodeMirror value={value} minHeight="120px" extensions={[language]} onChange={onChange} />;
}
