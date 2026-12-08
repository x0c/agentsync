import { useMemo } from 'react'
import ReactMarkdown from 'react-markdown'
import rehypeSlug from 'rehype-slug'
import remarkGfm from 'remark-gfm'

export interface HeadingItem {
  level: number
  text: string
  id: string
}

interface FrontmatterField {
  key: string
  value: string
}

function parseFrontmatter(raw: string): { fields: FrontmatterField[]; body: string } {
  const normalized = raw.replace(/\r\n/g, '\n')
  if (!normalized.startsWith('---\n')) {
    return { fields: [], body: normalized }
  }
  const endIdx = normalized.indexOf('\n---', 4)
  if (endIdx < 0) {
    return { fields: [], body: normalized }
  }
  const afterEnd = endIdx + 4
  if (afterEnd < normalized.length && normalized[afterEnd] !== '\n') {
    return { fields: [], body: normalized }
  }
  const yamlBlock = normalized.slice(4, endIdx)
  const body = normalized.slice(afterEnd).replace(/^\n+/, '')

  const fields: FrontmatterField[] = []
  let currentKey = ''
  let currentValLines: string[] = []

  const flush = () => {
    if (!currentKey) return
    let val = currentValLines.join('\n').trim()
    if ((val.startsWith('"') && val.endsWith('"')) || (val.startsWith("'") && val.endsWith("'"))) {
      val = val.slice(1, -1)
    }
    fields.push({ key: currentKey, value: val })
    currentKey = ''
    currentValLines = []
  }

  for (const line of yamlBlock.split('\n')) {
    const m = line.match(/^([A-Za-z0-9_-]+):\s*(.*)$/)
    if (m && !line.startsWith(' ') && !line.startsWith('\t')) {
      flush()
      currentKey = m[1]
      const rest = m[2].trim()
      if (rest && rest !== '|' && rest !== '>' && rest !== '|-' && rest !== '>-') {
        currentValLines.push(rest)
      }
    } else if (currentKey) {
      currentValLines.push(line.trim())
    }
  }
  flush()

  return { fields, body }
}

function slugifyHeading(text: string): string {
  return text
    .toLowerCase()
    .trim()
    .replace(/[`*_~()[\]{}<>'".,:;!?/\\|+=@#$%^&]/g, '')
    .replace(/\s+/g, '-')
}

export function extractHeadings(markdown: string): HeadingItem[] {
  const { body } = parseFrontmatter(markdown)
  const lines = body.split('\n')
  const items: HeadingItem[] = []
  let inFence = false
  const seen = new Map<string, number>()

  for (const line of lines) {
    if (line.trim().startsWith('```')) {
      inFence = !inFence
      continue
    }
    if (inFence) continue
    const match = line.match(/^(#{1,3})\s+(.+?)\s*#*$/)
    if (!match) continue
    const level = match[1].length
    const text = match[2].replace(/\[([^\]]+)\]\([^)]+\)/g, '$1').replace(/[`*_]/g, '').trim()
    const base = slugifyHeading(text)
    const count = seen.get(base) ?? 0
    seen.set(base, count + 1)
    const id = count === 0 ? base : `${base}-${count}`
    items.push({ level, text, id })
  }
  return items
}

function resolveRelativeDocPath(currentPath: string, href: string): string | null {
  if (!href || href.startsWith('#') || /^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(href)) {
    return null
  }
  const cleanHref = href.split('#')[0].split('?')[0]
  if (!cleanHref) return null
  const baseParts = currentPath.split('/').slice(0, -1)
  const relParts = cleanHref.split('/')
  const stack = [...baseParts]
  for (const part of relParts) {
    if (!part || part === '.') continue
    if (part === '..') {
      if (stack.length === 0) return null
      stack.pop()
    } else {
      stack.push(part)
    }
  }
  return stack.join('/')
}

interface MarkdownPreviewProps {
  content: string
  currentPath?: string
  onNavigateDoc?: (relPath: string) => void
  className?: string
}

function stripInternalCommentMarkers(markdown: string): string {
  const lines = markdown.split('\n')
  const out: string[] = []
  let inFence = false
  for (const line of lines) {
    if (line.trim().startsWith('```')) {
      inFence = !inFence
      out.push(line)
      continue
    }
    if (!inFence && /^\s*<!--\s*(?:agentsync|managed):[^>]*-->\s*$/i.test(line)) {
      continue
    }
    out.push(line)
  }
  return out.join('\n')
}

export function MarkdownPreview({ content, currentPath = 'AGENTS.md', onNavigateDoc, className = '' }: MarkdownPreviewProps) {
  const { fields, body } = useMemo(() => {
    const parsed = parseFrontmatter(content)
    return { fields: parsed.fields, body: stripInternalCommentMarkers(parsed.body) }
  }, [content])

  const components = useMemo(
    () => ({
      a({ href, children, ...props }: React.AnchorHTMLAttributes<HTMLAnchorElement>) {
        if (href && onNavigateDoc) {
          const resolved = resolveRelativeDocPath(currentPath, href)
          if (resolved) {
            return (
              <a
                {...props}
                href={`#${resolved}`}
                onClick={(e) => {
                  e.preventDefault()
                  onNavigateDoc(resolved)
                }}
              >
                {children}
              </a>
            )
          }
        }
        const isExternal = href && /^https?:\/\//i.test(href)
        return (
          <a
            {...props}
            href={href}
            target={isExternal ? '_blank' : undefined}
            rel={isExternal ? 'noreferrer noopener' : undefined}
          >
            {children}
          </a>
        )
      },
    }),
    [currentPath, onNavigateDoc],
  )

  return (
    <div className={className}>
      {fields.length > 0 && (
        <div className="mb-5 overflow-hidden rounded-lg border border-border bg-muted/30 text-xs">
          <div className="divide-y divide-border">
            {fields.map((f) => (
              <div key={f.key} className="grid grid-cols-[110px_1fr] gap-3 px-3.5 py-2">
                <span className="font-mono text-muted-foreground">{f.key}</span>
                <span className="leading-relaxed text-foreground whitespace-pre-wrap">{f.value}</span>
              </div>
            ))}
          </div>
        </div>
      )}
      <div className="markdown-prose">
        <ReactMarkdown remarkPlugins={[remarkGfm]} rehypePlugins={[rehypeSlug]} components={components}>
          {body}
        </ReactMarkdown>
      </div>
    </div>
  )
}
