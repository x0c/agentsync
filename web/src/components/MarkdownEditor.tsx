import { markdown } from '@codemirror/lang-markdown'
import { EditorView } from '@codemirror/view'
import CodeMirror from '@uiw/react-codemirror'
import { useEffect, useMemo } from 'react'

const darkContrastTheme = EditorView.theme(
  {
    '.cm-gutters': {
      color: '#a1a1aa',
    },
    '.cm-activeLineGutter': {
      color: '#e4e4e7',
    },
  },
  { dark: true },
)

interface MarkdownEditorProps {
  value: string
  onChange: (next: string) => void
  onSave?: () => void
  isDark?: boolean
  height?: string
}

export default function MarkdownEditor({
  value,
  onChange,
  onSave,
  isDark = false,
  height = 'calc(100dvh - 220px)',
}: MarkdownEditorProps) {
  useEffect(() => {
    if (!onSave) return
    const handler = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
        e.preventDefault()
        onSave()
      }
    }
    window.addEventListener('keydown', handler)
    return () => window.removeEventListener('keydown', handler)
  }, [onSave])

  const extensions = useMemo(
    () => (isDark ? [markdown(), EditorView.lineWrapping, darkContrastTheme] : [markdown(), EditorView.lineWrapping]),
    [isDark],
  )

  return (
    <div className="overflow-hidden rounded-lg border border-border bg-card">
      <CodeMirror
        value={value}
        height={height}
        theme={isDark ? 'dark' : 'light'}
        extensions={extensions}
        onChange={onChange}
        basicSetup={{
          lineNumbers: true,
          foldGutter: false,
          highlightActiveLine: true,
          autocompletion: false,
        }}
        style={{ fontSize: '13px', fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace' }}
      />
    </div>
  )
}
