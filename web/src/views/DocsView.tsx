import { Button, Input, LoadingButton, Panel, Skeleton, toast } from '@x0c/ui'
import { ArrowLeft, ArrowRight, ChevronDown, ChevronRight, Columns2, Eye, FileText, Network, Pencil, Save } from 'lucide-react'
import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, formatBytes } from '../api/client'
import type { DocEntry, DocGraphResponse } from '../api/types'
import { MarkdownPreview, extractHeadings } from '../components/MarkdownPreview'
import { useI18n } from '../i18n'

const MarkdownEditor = lazy(() => import('../components/MarkdownEditor'))
const DocGraphView = lazy(() => import('../components/DocGraphView'))

interface DocsViewProps {
  activePath: string
  onSelectPath: (path: string) => void
  isDark: boolean
  onSaved?: () => void
  onDirtyChange?: (dirty: boolean) => void
}

type ViewMode = 'preview' | 'edit' | 'split' | 'graph'
type RightTab = 'toc' | 'links'

export function DocsView({ activePath, onSelectPath, isDark, onSaved, onDirtyChange }: DocsViewProps) {
  const { t } = useI18n()
  const [docs, setDocs] = useState<DocEntry[]>([])
  const [graph, setGraph] = useState<DocGraphResponse | null>(null)
  const [filter, setFilter] = useState('')
  const [mode, setMode] = useState<ViewMode>('preview')
  const [rightTab, setRightTab] = useState<RightTab>('toc')
  const [mobileTreeOpen, setMobileTreeOpen] = useState(false)
  const [mobileMetaOpen, setMobileMetaOpen] = useState(false)
  const [content, setContent] = useState('')
  const [savedContent, setSavedContent] = useState('')
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [history, setHistory] = useState<string[]>([activePath || 'AGENTS.md'])
  const [histIdx, setHistIdx] = useState(0)
  const loadGen = useRef(0)

  const currentPath = activePath || 'AGENTS.md'
  const isDirty = content !== savedContent

  useEffect(() => {
    onDirtyChange?.(isDirty)
    return () => {
      onDirtyChange?.(false)
    }
  }, [isDirty, onDirtyChange])

  const refreshGraph = useCallback(() => {
    api
      .docGraph()
      .then((res) => setGraph(res))
      .catch(() => {})
  }, [])

  useEffect(() => {
    let active = true
    api
      .listDocs()
      .then((res) => {
        if (active) setDocs(res.files ?? [])
      })
      .catch(() => {})
    api
      .docGraph()
      .then((res) => {
        if (active) setGraph(res)
      })
      .catch(() => {})
    return () => {
      active = false
    }
  }, [])

  useEffect(() => {
    const gen = ++loadGen.current
    const ctrl = new AbortController()
    setLoading(true)
    setError(null)
    api
      .readDoc(currentPath, ctrl.signal)
      .then((res) => {
        if (gen !== loadGen.current) return
        setContent(res.content)
        setSavedContent(res.content)
        setLoading(false)
      })
      .catch((err) => {
        if (gen !== loadGen.current || ctrl.signal.aborted) return
        setError(err instanceof Error ? err.message : t('docs.loadFailed'))
        setLoading(false)
      })
    return () => ctrl.abort()
  }, [currentPath, t])

  const navigateTo = useCallback(
    (nextPath: string) => {
      if (nextPath === currentPath) {
        if (mode === 'graph') setMode('preview')
        setMobileTreeOpen(false)
        return
      }
      if (isDirty && !window.confirm(t('docs.discardConfirm'))) return
      setHistory((prev) => [...prev.slice(0, histIdx + 1), nextPath])
      setHistIdx((i) => i + 1)
      onSelectPath(nextPath)
      setMobileTreeOpen(false)
      if (mode === 'graph') setMode('preview')
    },
    [currentPath, histIdx, isDirty, mode, onSelectPath, t],
  )

  const goBack = () => {
    if (histIdx <= 0) return
    if (isDirty && !window.confirm(t('docs.discardConfirm'))) return
    const nextIdx = histIdx - 1
    setHistIdx(nextIdx)
    onSelectPath(history[nextIdx])
  }

  const goForward = () => {
    if (histIdx >= history.length - 1) return
    if (isDirty && !window.confirm(t('docs.discardConfirm'))) return
    const nextIdx = histIdx + 1
    setHistIdx(nextIdx)
    onSelectPath(history[nextIdx])
  }

  const handleSave = useCallback(async () => {
    if (saving || !isDirty) return
    setSaving(true)
    try {
      const res = await api.writeDoc(currentPath, content)
      setSavedContent(content)
      setDocs((prev) =>
        prev.map((d) => (d.path === currentPath ? { ...d, size: res.bytes, modTime: res.modTime } : d)),
      )
      toast.success(t('docs.savedToast', { path: currentPath }))
      refreshGraph()
      onSaved?.()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('docs.saveFailed'))
    } finally {
      setSaving(false)
    }
  }, [content, currentPath, isDirty, onSaved, refreshGraph, saving, t])

  const groupedDocs = useMemo(() => {
    const q = filter.trim().toLowerCase()
    const filtered = q
      ? docs.filter((d) => d.path.toLowerCase().includes(q) || d.name.toLowerCase().includes(q))
      : docs
    return {
      global: filtered.filter((d) => d.category === 'global'),
      overlay: filtered.filter((d) => d.category === 'overlay'),
      docs: filtered.filter((d) => d.category === 'docs'),
    }
  }, [docs, filter])

  const headings = useMemo(() => extractHeadings(content), [content])

  const localLinks = useMemo(() => {
    if (!graph) return { backlinks: [] as string[], outlinks: [] as Array<{ target: string; broken: boolean }> }
    const backlinks = graph.edges.filter((e) => e.target === currentPath).map((e) => e.source)
    const outlinks = graph.edges
      .filter((e) => e.source === currentPath)
      .map((e) => ({ target: e.target, broken: e.broken }))
    return { backlinks, outlinks }
  }, [graph, currentPath])

  const showRightSidebar = mode === 'preview'

  if (mode === 'graph') {
    return (
      <Panel flush className="mb-0 flex flex-col">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-2.5">
          <div className="flex items-center gap-2 text-xs">
            <Network className="h-3.5 w-3.5 text-muted-foreground" />
            <span className="font-semibold text-foreground">{t('docs.graphTitle')}</span>
            {graph && (
              <span className="text-muted-foreground">
                {t('docs.graphSummary', { docs: graph.stats.totalDocs, edges: graph.stats.totalEdges })}
              </span>
            )}
          </div>
          <ModeSwitch mode={mode} onChange={setMode} />
        </div>
        <div className="p-4">
          {graph ? (
            <Suspense fallback={<Skeleton className="h-[520px] w-full rounded-lg" />}>
              <DocGraphView graph={graph} activePath={currentPath} onOpenDoc={navigateTo} />
            </Suspense>
          ) : (
            <Skeleton className="h-[520px] w-full rounded-lg" />
          )}
        </div>
      </Panel>
    )
  }

  const renderRightSidebarContent = () => (
    <>
      <div className="flex items-center gap-2 border-b border-border pb-1.5" role="tablist">
        <button
          type="button"
          role="tab"
          aria-selected={rightTab === 'toc'}
          onClick={() => setRightTab('toc')}
          className={`inline-flex min-h-7 items-center rounded px-1.5 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
            rightTab === 'toc' ? 'font-semibold text-foreground' : 'text-muted-foreground hover:text-foreground'
          }`}
        >
          {t('docs.outline')}
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={rightTab === 'links'}
          onClick={() => setRightTab('links')}
          className={`inline-flex min-h-7 items-center rounded px-1.5 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
            rightTab === 'links'
              ? 'font-semibold text-foreground'
              : 'text-muted-foreground hover:text-foreground'
          }`}
        >
          {t('docs.links', { count: localLinks.backlinks.length + localLinks.outlinks.length })}
        </button>
      </div>

      {rightTab === 'toc' ? (
        <nav className="max-h-[calc(100dvh-160px)] space-y-1 overflow-y-auto border-l border-border pl-3">
          {headings.length === 0 ? (
            <p className="text-muted-foreground">{t('docs.noHeadings')}</p>
          ) : (
            headings.map((h) => (
              <a
                key={h.id}
                href={`#${h.id}`}
                className={`block truncate py-0.5 text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
                  h.level === 2 ? 'pl-2' : h.level >= 3 ? 'pl-4' : ''
                }`}
              >
                {h.text}
              </a>
            ))
          )}
        </nav>
      ) : (
        <div className="max-h-[calc(100dvh-160px)] space-y-4 overflow-y-auto">
          <div>
            <div className="mb-1.5 text-[11px] font-medium text-muted-foreground">
              {t('docs.referencedBy', { count: localLinks.backlinks.length })}
            </div>
            {localLinks.backlinks.length === 0 ? (
              <p className="text-[11px] text-muted-foreground">{t('docs.noBacklinks')}</p>
            ) : (
              <div className="space-y-1">
                {localLinks.backlinks.map((src) => (
                  <button
                    key={src}
                    type="button"
                    onClick={() => navigateTo(src)}
                    className="block w-full break-all text-left font-mono text-[11px] leading-snug text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    title={src}
                  >
                    {src.replace(/^docs\//, '')}
                  </button>
                ))}
              </div>
            )}
          </div>

          <div>
            <div className="mb-1.5 text-[11px] font-medium text-muted-foreground">
              {t('docs.linksTo', { count: localLinks.outlinks.length })}
            </div>
            {localLinks.outlinks.length === 0 ? (
              <p className="text-[11px] text-muted-foreground">{t('docs.noOutlinks')}</p>
            ) : (
              <div className="space-y-1.5">
                {localLinks.outlinks.map((edge) =>
                  edge.broken ? (
                    <div
                      key={edge.target}
                      className="flex flex-wrap items-baseline gap-x-1 gap-y-0.5 font-mono text-[11px] leading-snug text-red-600 dark:text-red-400"
                      title={t('docs.brokenLinkTitle', { target: edge.target })}
                    >
                      <span className="break-all">{edge.target.replace(/^docs\//, '')}</span>
                      <span className="shrink-0 whitespace-nowrap font-sans text-[10px] font-medium">
                        {t('docs.missingTag')}
                      </span>
                    </div>
                  ) : (
                    <button
                      key={edge.target}
                      type="button"
                      onClick={() => navigateTo(edge.target)}
                      className="block w-full break-all text-left font-mono text-[11px] leading-snug text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      title={edge.target}
                    >
                      {edge.target.replace(/^docs\//, '')}
                    </button>
                  ),
                )}
              </div>
            )}
          </div>
        </div>
      )}
    </>
  )

  return (
    <div className="grid gap-5 lg:grid-cols-12">
      {/* Left File Tree (collapsible on <lg so mobile reader starts near top) */}
      <Panel flush className="mb-0 flex min-w-0 flex-col lg:col-span-3">
        <button
          type="button"
          aria-expanded={mobileTreeOpen}
          onClick={() => setMobileTreeOpen((v) => !v)}
          className="flex items-center justify-between gap-2 border-b border-border px-3.5 py-2.5 text-left text-xs font-medium text-foreground lg:hidden"
        >
          <span className="flex min-w-0 items-center gap-2">
            {mobileTreeOpen ? <ChevronDown className="h-3.5 w-3.5 shrink-0" /> : <ChevronRight className="h-3.5 w-3.5 shrink-0" />}
            <span className="truncate font-mono">{currentPath}</span>
          </span>
          <span className="shrink-0 text-[11px] text-muted-foreground">{docs.length}</span>
        </button>
        <div className={`${mobileTreeOpen ? 'block' : 'hidden'} lg:block`}>
          <div className="border-b border-border p-3">
            <Input
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder={t('docs.filterPlaceholder')}
              className="h-8 w-full text-xs"
            />
          </div>
          <div className="max-h-[45dvh] space-y-4 overflow-y-auto p-2.5 text-xs lg:max-h-[calc(100dvh-210px)]">
            {groupedDocs.global.length > 0 && (
              <div>
                <div className="px-2 pb-1 text-[11px] font-medium text-muted-foreground">{t('docs.group.global')}</div>
                {groupedDocs.global.map((d) => (
                  <DocRow key={d.path} doc={d} active={currentPath === d.path} onSelect={navigateTo} />
                ))}
              </div>
            )}
            {groupedDocs.overlay.length > 0 && (
              <div>
                <div className="px-2 pb-1 text-[11px] font-medium text-muted-foreground">{t('docs.group.overlay')}</div>
                {groupedDocs.overlay.map((d) => (
                  <DocRow key={d.path} doc={d} active={currentPath === d.path} onSelect={navigateTo} />
                ))}
              </div>
            )}
            {groupedDocs.docs.length > 0 && (
              <div>
                <div className="px-2 pb-1 text-[11px] font-medium text-muted-foreground">
                  {t('docs.group.knowledge', { count: groupedDocs.docs.length })}
                </div>
                {groupedDocs.docs.map((d) => (
                  <DocRow key={d.path} doc={d} active={currentPath === d.path} onSelect={navigateTo} />
                ))}
              </div>
            )}
          </div>
        </div>
      </Panel>

      {/* Center Reader / Editor */}
      <div className={`min-w-0 ${showRightSidebar ? 'lg:col-span-7' : 'lg:col-span-9'}`}>
        <Panel flush className="mb-0 flex min-w-0 flex-col">
          {/* Document Toolbar */}
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-2.5">
            <div className="flex min-w-0 items-center gap-1.5">
              <Button
                type="button"
                size="icon"
                variant="ghost"
                className="h-7 w-7"
                disabled={histIdx <= 0}
                onClick={goBack}
                aria-label={t('docs.back')}
              >
                <ArrowLeft className="h-3.5 w-3.5" />
              </Button>
              <Button
                type="button"
                size="icon"
                variant="ghost"
                className="h-7 w-7"
                disabled={histIdx >= history.length - 1}
                onClick={goForward}
                aria-label={t('docs.forward')}
              >
                <ArrowRight className="h-3.5 w-3.5" />
              </Button>
              <span className="truncate font-mono text-xs font-medium text-foreground">{currentPath}</span>
              {isDirty && <span className="text-[11px] text-amber-600 dark:text-amber-400">{t('docs.unsaved')}</span>}
            </div>

            <div className="flex items-center gap-2">
              <ModeSwitch mode={mode} onChange={setMode} />

              {mode !== 'preview' && (
                <LoadingButton
                  size="sm"
                  className="h-7 gap-1 px-2.5 text-xs"
                  pending={saving}
                  disabled={!isDirty}
                  onClick={handleSave}
                >
                  <Save className="h-3 w-3" />
                  {t('docs.save')}
                </LoadingButton>
              )}
            </div>
          </div>

          {/* Mobile/tablet (<lg) Outline & Links drawer */}
          {showRightSidebar && (
            <div className="border-b border-border lg:hidden">
              <button
                type="button"
                aria-expanded={mobileMetaOpen}
                onClick={() => setMobileMetaOpen((v) => !v)}
                className="flex w-full items-center justify-between px-4 py-2 text-xs text-muted-foreground hover:text-foreground"
              >
                <span className="flex items-center gap-1.5 font-medium">
                  {mobileMetaOpen ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                  <span>
                    {t('docs.outline')} · {t('docs.links', { count: localLinks.backlinks.length + localLinks.outlinks.length })}
                  </span>
                </span>
              </button>
              {mobileMetaOpen && <div className="space-y-3 border-t border-border bg-muted/20 px-4 py-3 text-xs">{renderRightSidebarContent()}</div>}
            </div>
          )}

          {/* Document Body */}
          <div className="p-5">
            {loading ? (
              <div className="space-y-3">
                <Skeleton className="h-6 w-48" />
                <Skeleton className="h-4 w-full" />
                <Skeleton className="h-4 w-5/6" />
                <Skeleton className="h-4 w-4/6" />
              </div>
            ) : error ? (
              <p className="text-sm text-destructive">{error}</p>
            ) : mode === 'preview' ? (
              <div className="mx-auto max-w-3xl">
                <MarkdownPreview content={content} currentPath={currentPath} onNavigateDoc={navigateTo} />
              </div>
            ) : mode === 'edit' ? (
              <Suspense fallback={<Skeleton className="h-96 w-full" />}>
                <MarkdownEditor value={content} onChange={setContent} onSave={handleSave} isDark={isDark} />
              </Suspense>
            ) : (
              <div className="grid gap-4 xl:grid-cols-2">
                <div className="min-w-0">
                  <Suspense fallback={<Skeleton className="h-96 w-full" />}>
                    <MarkdownEditor value={content} onChange={setContent} onSave={handleSave} isDark={isDark} />
                  </Suspense>
                </div>
                <div className="min-w-0 max-h-[calc(100dvh-220px)] overflow-y-auto rounded-lg border border-border bg-card p-5">
                  <MarkdownPreview content={content} currentPath={currentPath} onNavigateDoc={navigateTo} />
                </div>
              </div>
            )}
          </div>
        </Panel>
      </div>

      {/* Right Floating Sidebar: TOC + Local Links */}
      {showRightSidebar && (
        <aside className="hidden min-w-0 lg:col-span-2 lg:block">
          <div className="sticky top-16 space-y-3 text-xs">
            {renderRightSidebarContent()}
          </div>
        </aside>
      )}
    </div>
  )
}

function ModeSwitch({ mode, onChange }: { mode: ViewMode; onChange: (m: ViewMode) => void }) {
  const { t } = useI18n()
  return (
    <div className="inline-flex rounded-md border border-border bg-muted/50 p-0.5" role="group">
      {(
        [
          { id: 'preview', label: t('docs.mode.read'), icon: Eye },
          { id: 'edit', label: t('docs.mode.edit'), icon: Pencil },
          { id: 'split', label: t('docs.mode.split'), icon: Columns2 },
          { id: 'graph', label: t('docs.mode.graph'), icon: Network },
        ] as const
      ).map((item) => {
        const Icon = item.icon
        const active = mode === item.id
        return (
          <button
            key={item.id}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(item.id)}
            className={`inline-flex h-7 items-center gap-1 rounded px-2 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
              active ? 'bg-background font-medium text-foreground shadow-xs' : 'text-muted-foreground hover:text-foreground'
            }`}
          >
            <Icon className="h-3 w-3" />
            <span>{item.label}</span>
          </button>
        )
      })}
    </div>
  )
}

function DocRow({
  doc,
  active,
  onSelect,
}: {
  doc: DocEntry
  active: boolean
  onSelect: (path: string) => void
}) {
  const label = doc.path.startsWith('docs/') ? doc.path.slice(5) : doc.path
  return (
    <button
      type="button"
      onClick={() => onSelect(doc.path)}
      className={`flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left transition-colors ${
        active ? 'bg-accent font-medium text-foreground' : 'text-muted-foreground hover:bg-accent/60 hover:text-foreground'
      }`}
    >
      <span className="flex min-w-0 items-center gap-1.5">
        <FileText className="h-3.5 w-3.5 shrink-0 opacity-70" />
        <span className="truncate">{label}</span>
      </span>
      <span className="shrink-0 font-mono text-[10px] opacity-60">{formatBytes(doc.size)}</span>
    </button>
  )
}
