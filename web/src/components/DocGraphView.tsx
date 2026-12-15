import { Badge, Button, Input } from '@x0c/ui'
import { AlertTriangle, ArrowRight, BookOpen, ChevronRight, Compass, FileText, FolderTree, Link2Off } from 'lucide-react'
import { useMemo, useState } from 'react'
import { formatBytes } from '../api/client'
import type { DocGraphResponse, GraphNode } from '../api/types'
import { formatDocKind, useI18n } from '../i18n'

type GraphSubMode = 'architecture' | 'focus' | 'issues'

interface DocGraphViewProps {
  graph: DocGraphResponse
  activePath: string
  onOpenDoc: (path: string) => void
}

function humanizeDocTitle(node: GraphNode): string {
  if (node.id === 'AGENTS.md') return 'AGENTS.md'
  if (node.kind === 'overlay') return node.id.replace(/^instructions\//, '')
  const raw = node.label
  if (/^[A-Z0-9_]+$/.test(raw)) {
    return raw
      .split('_')
      .map((w) => (w.length <= 3 ? w : w.charAt(0) + w.slice(1).toLowerCase()))
      .join(' ')
  }
  return node.label
}

export default function DocGraphView({ graph, activePath, onOpenDoc }: DocGraphViewProps) {
  const { t } = useI18n()
  const [subMode, setSubMode] = useState<GraphSubMode>('architecture')
  const [selectedHubId, setSelectedHubId] = useState<string>('AGENTS.md')
  const [hubSearch, setHubSearch] = useState('')
  const [focusId, setFocusId] = useState<string>(() =>
    graph.nodes.some((n) => n.id === activePath) ? activePath : 'AGENTS.md',
  )
  const [focusTrail, setFocusTrail] = useState<string[]>(() => [
    graph.nodes.some((n) => n.id === activePath) ? activePath : 'AGENTS.md',
  ])
  const [focusSearch, setFocusSearch] = useState('')

  const nodeById = useMemo(() => new Map(graph.nodes.map((n) => [n.id, n])), [graph.nodes])

  const outEdgesBySource = useMemo(() => {
    const map = new Map<string, Array<{ target: string; broken: boolean }>>()
    for (const e of graph.edges) {
      const list = map.get(e.source) ?? []
      list.push({ target: e.target, broken: e.broken })
      map.set(e.source, list)
    }
    return map
  }, [graph.edges])

  const inEdgesByTarget = useMemo(() => {
    const map = new Map<string, string[]>()
    for (const e of graph.edges) {
      const list = map.get(e.target) ?? []
      list.push(e.source)
      map.set(e.target, list)
    }
    return map
  }, [graph.edges])

  const rootNode = nodeById.get('AGENTS.md') ?? null
  const overlays = useMemo(() => graph.nodes.filter((n) => n.kind === 'overlay'), [graph.nodes])
  const hubs = useMemo(
    () =>
      graph.nodes
        .filter((n) => n.kind === 'index')
        .sort((a, b) => b.outDegree - a.outDegree || a.id.localeCompare(b.id)),
    [graph.nodes],
  )
  const orphans = useMemo(() => graph.nodes.filter((n) => n.orphan), [graph.nodes])
  const brokenEdges = useMemo(() => graph.edges.filter((e) => e.broken), [graph.edges])
  const issueCount = orphans.length + brokenEdges.length

  const selectedHub = nodeById.get(selectedHubId) ?? rootNode ?? hubs[0] ?? null
  const hubChildren = useMemo(() => {
    if (!selectedHub) return []
    const q = hubSearch.trim().toLowerCase()
    const out = outEdgesBySource.get(selectedHub.id) ?? []
    return out
      .map((e) => ({
        edge: e,
        node: nodeById.get(e.target) ?? {
          id: e.target,
          label: e.target,
          kind: 'missing' as const,
          size: 0,
          inDegree: 1,
          outDegree: 0,
          orphan: false,
        },
      }))
      .filter(({ node }) => {
        if (!q) return true
        return node.id.toLowerCase().includes(q) || humanizeDocTitle(node).toLowerCase().includes(q)
      })
  }, [hubSearch, nodeById, outEdgesBySource, selectedHub])

  const walkToFocus = (nextId: string) => {
    setFocusId(nextId)
    setSubMode('focus')
    setFocusSearch('')
    setFocusTrail((prev) => {
      const idx = prev.indexOf(nextId)
      if (idx >= 0) return prev.slice(0, idx + 1)
      return [...prev.slice(-4), nextId]
    })
  }

  const focusNode = nodeById.get(focusId) ?? rootNode ?? graph.nodes[0] ?? null
  const focusBacklinks = useMemo(() => {
    if (!focusNode) return []
    return (inEdgesByTarget.get(focusNode.id) ?? [])
      .map((id) => nodeById.get(id))
      .filter((n): n is GraphNode => Boolean(n))
  }, [focusNode, inEdgesByTarget, nodeById])

  const focusOutlinks = useMemo(() => {
    if (!focusNode) return []
    return (outEdgesBySource.get(focusNode.id) ?? []).map((e) => ({
      edge: e,
      node: nodeById.get(e.target) ?? {
        id: e.target,
        label: e.target,
        kind: 'missing' as const,
        size: 0,
        inDegree: 1,
        outDegree: 0,
        orphan: false,
      },
    }))
  }, [focusNode, nodeById, outEdgesBySource])

  const focusSearchMatches = useMemo(() => {
    const q = focusSearch.trim().toLowerCase()
    if (!q) return []
    return graph.nodes
      .filter((n) => n.kind !== 'missing' && (n.id.toLowerCase().includes(q) || humanizeDocTitle(n).toLowerCase().includes(q)))
      .slice(0, 8)
  }, [focusSearch, graph.nodes])

  return (
    <div className="flex flex-col gap-4">
      {/* Mode bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-1.5" role="group">
          <button
            type="button"
            aria-pressed={subMode === 'architecture'}
            onClick={() => setSubMode('architecture')}
            className={`inline-flex h-8 items-center gap-1.5 rounded-md border px-3 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
              subMode === 'architecture'
                ? 'border-foreground bg-foreground font-medium text-background'
                : 'border-border bg-card text-muted-foreground hover:bg-accent hover:text-foreground'
            }`}
          >
            <FolderTree className="h-3.5 w-3.5" />
            <span>{hubs.length === 1 ? t('graph.mode.hierarchyOne') : t('graph.mode.hierarchy', { count: hubs.length })}</span>
          </button>
          <button
            type="button"
            aria-pressed={subMode === 'focus'}
            onClick={() => setSubMode('focus')}
            className={`inline-flex h-8 items-center gap-1.5 rounded-md border px-3 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
              subMode === 'focus'
                ? 'border-foreground bg-foreground font-medium text-background'
                : 'border-border bg-card text-muted-foreground hover:bg-accent hover:text-foreground'
            }`}
          >
            <Compass className="h-3.5 w-3.5" />
            <span>{t('graph.mode.focus')}</span>
          </button>
          <button
            type="button"
            aria-pressed={subMode === 'issues'}
            onClick={() => setSubMode('issues')}
            className={`inline-flex h-8 items-center gap-1.5 rounded-md border px-3 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
              subMode === 'issues'
                ? 'border-foreground bg-foreground font-medium text-background'
                : 'border-border bg-card text-muted-foreground hover:bg-accent hover:text-foreground'
            }`}
          >
            <AlertTriangle className="h-3.5 w-3.5" />
            <span>{t('graph.mode.health')}</span>
            {issueCount > 0 && (
              <span
                className={`rounded px-1.5 py-0.2 font-mono text-[10px] font-medium ${
                  subMode === 'issues' ? 'bg-background/20 text-background' : 'bg-amber-500/15 text-amber-800 dark:text-amber-300'
                }`}
              >
                {issueCount}
              </span>
            )}
          </button>
        </div>

        <div className="text-xs text-muted-foreground">
          {t('graph.stats.base', { docs: graph.stats.totalDocs, edges: graph.stats.totalEdges })}
          {graph.stats.orphanCount > 0
            ? graph.stats.orphanCount === 1
              ? t('graph.stats.orphanOne')
              : t('graph.stats.orphans', { count: graph.stats.orphanCount })
            : ''}
          {graph.stats.brokenCount > 0 ? t('graph.stats.broken', { count: graph.stats.brokenCount }) : ''}
        </div>
      </div>

      {/* MODE 1: Expandable 3-Tier Hierarchy Map */}
      {subMode === 'architecture' && (
        <div className="grid gap-4 lg:grid-cols-12">
          {/* Tier 1: Entry & Overlays */}
          <div className="flex flex-col gap-3 lg:col-span-3">
            <div className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground">{t('graph.entryPoint')}</div>
            {rootNode && (
              <button
                type="button"
                onClick={() => {
                  setSelectedHubId(rootNode.id)
                  setHubSearch('')
                }}
                className={`w-full rounded-lg border p-3.5 text-left transition-colors ${
                  selectedHub?.id === rootNode.id
                    ? 'border-foreground bg-accent/60'
                    : 'border-border bg-card hover:bg-accent/40'
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono text-xs font-semibold text-foreground">AGENTS.md</span>
                  <Badge variant="outline" className="font-mono text-[10px] font-normal">
                    {t('graph.linksCount', { count: rootNode.outDegree })}
                  </Badge>
                </div>
                <p className="mt-1 text-[11px] text-muted-foreground">{t('graph.rootDesc')}</p>
              </button>
            )}

            {overlays.length > 0 && (
              <div className="mt-2 flex flex-col gap-2">
                <div className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
                  {t('graph.toolOverlays', { count: overlays.length })}
                </div>
                {overlays.map((ov) => (
                  <button
                    key={ov.id}
                    type="button"
                    onClick={() => onOpenDoc(ov.id)}
                    className="flex items-center justify-between gap-2 rounded-lg border border-border bg-card px-3 py-2 text-left text-xs transition-colors hover:bg-accent/40"
                  >
                    <span className="truncate font-mono text-foreground">{ov.id.replace(/^instructions\//, '')}</span>
                    <span className="shrink-0 font-mono text-[10px] text-muted-foreground">{formatBytes(ov.size)}</span>
                  </button>
                ))}
              </div>
            )}
          </div>

          {/* Tier 2: Index Hubs */}
          <div className="flex flex-col gap-2.5 lg:col-span-4">
            <div className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
              {t('graph.indexHubs', { count: hubs.length })}
            </div>
            <div className="flex max-h-[calc(100dvh-300px)] flex-col gap-2 overflow-y-auto pr-1">
              {hubs.map((hub) => {
                const active = selectedHub?.id === hub.id
                return (
                  <button
                    key={hub.id}
                    type="button"
                    onClick={() => {
                      setSelectedHubId(hub.id)
                      setHubSearch('')
                    }}
                    className={`flex items-center justify-between gap-3 rounded-lg border px-3.5 py-2.5 text-left transition-colors ${
                      active ? 'border-foreground bg-accent/60' : 'border-border bg-card hover:bg-accent/40'
                    }`}
                  >
                    <div className="min-w-0">
                      <div className="truncate text-xs font-medium text-foreground">{humanizeDocTitle(hub)}</div>
                      <div className="mt-0.5 truncate font-mono text-[10px] text-muted-foreground">
                        {hub.id.replace(/^docs\//, '')}
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <Badge variant="outline" className="font-mono text-[10px] font-normal tabular-nums">
                        {hub.outDegree}
                      </Badge>
                      <ChevronRight className="h-3.5 w-3.5 text-muted-foreground/60" />
                    </div>
                  </button>
                )
              })}
            </div>
          </div>

          {/* Tier 3: Expanded Children of Selected Hub */}
          <div className="flex flex-col gap-2.5 lg:col-span-5">
            <div className="flex items-center justify-between gap-2">
              <div className="min-w-0 truncate text-[11px] font-medium tracking-wider text-muted-foreground">
                {selectedHub
                  ? t('graph.hubLinked', { title: humanizeDocTitle(selectedHub), count: hubChildren.length })
                  : t('graph.documents')}
              </div>
              {selectedHub && (
                <div className="flex shrink-0 items-center gap-2">
                  <button
                    type="button"
                    onClick={() => walkToFocus(selectedHub.id)}
                    className="text-[11px] text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
                  >
                    {t('graph.focus')}
                  </button>
                  <button
                    type="button"
                    onClick={() => onOpenDoc(selectedHub.id)}
                    className="text-[11px] text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
                  >
                    {selectedHub.kind === 'index' ? t('graph.openIndex') : t('graph.open')}
                  </button>
                </div>
              )}
            </div>

            <div className="flex flex-col overflow-hidden rounded-lg border border-border bg-card">
              <div className="border-b border-border p-2.5">
                <Input
                  value={hubSearch}
                  onChange={(e) => setHubSearch(e.target.value)}
                  placeholder={t('graph.filterLinkedPlaceholder')}
                  className="h-7 w-full text-xs"
                />
              </div>
              <div className="max-h-[calc(100dvh-345px)] divide-y divide-border overflow-y-auto">
                {hubChildren.length === 0 ? (
                  <div className="px-4 py-8 text-center text-xs text-muted-foreground">{t('graph.noLinkedMatch')}</div>
                ) : (
                  hubChildren.map(({ edge, node }) => (
                    <div
                      key={edge.target}
                      className="flex items-center justify-between gap-3 px-3.5 py-2.5 text-xs transition-colors hover:bg-accent/40"
                    >
                      <button
                        type="button"
                        disabled={edge.broken}
                        onClick={() => onOpenDoc(node.id)}
                        className="flex min-w-0 flex-1 items-start gap-2 text-left disabled:cursor-default"
                      >
                        {edge.broken ? (
                          <Link2Off className="mt-0.5 h-3.5 w-3.5 shrink-0 text-red-600 dark:text-red-400" />
                        ) : (
                          <FileText className="mt-0.5 h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                        )}
                        <div className="min-w-0">
                          <div
                            className={`truncate font-medium ${
                              edge.broken ? 'text-red-600 dark:text-red-400' : 'text-foreground'
                            }`}
                          >
                            {edge.broken ? `${node.id} ${t('docs.missingTag')}` : humanizeDocTitle(node)}
                          </div>
                          <div className="truncate font-mono text-[10px] text-muted-foreground">
                            {node.id.replace(/^docs\//, '')}
                          </div>
                        </div>
                      </button>

                      {!edge.broken && (
                        <div className="flex shrink-0 items-center gap-1.5">
                          <span className="font-mono text-[10px] text-muted-foreground tabular-nums">
                            {t('graph.inOut', { inCount: node.inDegree, outCount: node.outDegree })}
                          </span>
                          <Button
                            type="button"
                            size="sm"
                            variant="ghost"
                            className="h-6 px-2 text-[11px]"
                            onClick={() => walkToFocus(node.id)}
                          >
                            {t('graph.focus')}
                          </Button>
                        </div>
                      )}
                    </div>
                  ))
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* MODE 2: 3-Column 1-Hop Focus Walk */}
      {subMode === 'focus' && focusNode && (
        <div className="flex flex-col gap-4">
          {/* Search + Breadcrumb Trail */}
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
              {focusTrail.map((id, idx) => (
                <span key={`${id}-${idx}`} className="inline-flex items-center gap-1">
                  {idx > 0 && <ChevronRight className="h-3 w-3 opacity-50" />}
                  <button
                    type="button"
                    onClick={() => walkToFocus(id)}
                    className={`rounded px-1.5 py-0.5 font-mono text-[11px] transition-colors ${
                      id === focusNode.id
                        ? 'bg-accent font-medium text-foreground'
                        : 'hover:bg-accent/60 hover:text-foreground'
                    }`}
                  >
                    {id.replace(/^docs\//, '')}
                  </button>
                </span>
              ))}
            </div>

            <div className="relative">
              <Input
                value={focusSearch}
                onChange={(e) => setFocusSearch(e.target.value)}
                placeholder={t('graph.jumpPlaceholder')}
                className="h-8 w-60 text-xs"
              />
              {focusSearchMatches.length > 0 && (
                <div className="absolute right-0 top-9 z-20 w-72 overflow-hidden rounded-lg border border-border bg-popover shadow-md">
                  <div className="divide-y divide-border">
                    {focusSearchMatches.map((m) => (
                      <button
                        key={m.id}
                        type="button"
                        onClick={() => walkToFocus(m.id)}
                        className="flex w-full flex-col px-3 py-2 text-left text-xs hover:bg-accent"
                      >
                        <span className="truncate font-medium text-foreground">{humanizeDocTitle(m)}</span>
                        <span className="truncate font-mono text-[10px] text-muted-foreground">
                          {m.id.replace(/^docs\//, '')}
                        </span>
                      </button>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </div>

          {/* 3-Column Ego Graph */}
          <div className="grid items-start gap-4 lg:grid-cols-12">
            {/* Left: Referenced by (Backlinks) */}
            <div className="flex flex-col gap-2 lg:col-span-4">
              <div className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
                {t('docs.referencedBy', { count: focusBacklinks.length })}
              </div>
              <div className="flex max-h-[calc(100dvh-330px)] flex-col gap-2 overflow-y-auto pr-1">
                {focusBacklinks.length === 0 ? (
                  <div className="rounded-lg border border-dashed border-border p-4 text-xs text-muted-foreground">
                    {t('graph.noBacklinksHere')}
                  </div>
                ) : (
                  focusBacklinks.map((src) => (
                    <button
                      key={src.id}
                      type="button"
                      onClick={() => walkToFocus(src.id)}
                      className="flex items-center justify-between gap-2 rounded-lg border border-border bg-card px-3.5 py-2.5 text-left transition-colors hover:border-foreground/40 hover:bg-accent/40"
                    >
                      <div className="min-w-0">
                        <div className="truncate text-xs font-medium text-foreground">{humanizeDocTitle(src)}</div>
                        <div className="truncate font-mono text-[10px] text-muted-foreground">
                          {src.id.replace(/^docs\//, '')}
                        </div>
                      </div>
                      <ArrowRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground/60" />
                    </button>
                  ))
                )}
              </div>
            </div>

            {/* Center: Focused Document */}
            <div className="flex flex-col gap-2 lg:col-span-4">
              <div className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground">{t('graph.currentFocus')}</div>
              <div className="rounded-xl border-2 border-foreground bg-card p-5">
                <div className="flex items-center gap-2">
                  <Badge variant="outline" className="text-[10px] uppercase">
                    {formatDocKind(focusNode.kind, t)}
                  </Badge>
                  {focusNode.orphan && (
                    <Badge variant="outline" className="border-amber-500/50 text-[10px] text-amber-600 dark:text-amber-400">
                      {t('graph.orphan')}
                    </Badge>
                  )}
                </div>
                <h3 className="mt-2.5 text-base font-semibold leading-snug text-foreground">
                  {humanizeDocTitle(focusNode)}
                </h3>
                <div className="mt-1 break-all font-mono text-[11px] text-muted-foreground">{focusNode.id}</div>

                <div className="mt-4 grid grid-cols-2 gap-2 rounded-lg border border-border bg-muted/30 p-3 text-xs">
                  <div>
                    <div className="text-muted-foreground">{t('graph.backlinks')}</div>
                    <div className="mt-0.5 font-mono font-semibold">{focusNode.inDegree}</div>
                  </div>
                  <div>
                    <div className="text-muted-foreground">{t('graph.outlinks')}</div>
                    <div className="mt-0.5 font-mono font-semibold">{focusNode.outDegree}</div>
                  </div>
                </div>

                {focusNode.kind !== 'missing' && (
                  <Button className="mt-4 w-full gap-1.5" size="sm" onClick={() => onOpenDoc(focusNode.id)}>
                    <BookOpen className="h-3.5 w-3.5" />
                    {t('graph.openInReader')}
                  </Button>
                )}
              </div>
            </div>

            {/* Right: Links to (Outlinks) */}
            <div className="flex flex-col gap-2 lg:col-span-4">
              <div className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
                {t('docs.linksTo', { count: focusOutlinks.length })}
              </div>
              <div className="flex max-h-[calc(100dvh-330px)] flex-col gap-2 overflow-y-auto pr-1">
                {focusOutlinks.length === 0 ? (
                  <div className="rounded-lg border border-dashed border-border p-4 text-xs text-muted-foreground">
                    {t('graph.noOutlinksHere')}
                  </div>
                ) : (
                  focusOutlinks.map(({ edge, node }) =>
                    edge.broken ? (
                      <div
                        key={edge.target}
                        className="flex items-center justify-between gap-2 rounded-lg border border-red-500/40 bg-red-500/5 px-3.5 py-2.5 text-xs"
                      >
                        <div className="min-w-0">
                          <div className="break-all font-medium text-red-600 dark:text-red-400">{edge.target}</div>
                          <div className="text-[10px] text-red-700 dark:text-red-300">{t('graph.brokenNotFound')}</div>
                        </div>
                        <Link2Off className="h-3.5 w-3.5 shrink-0 text-red-600 dark:text-red-400" />
                      </div>
                    ) : (
                      <button
                        key={node.id}
                        type="button"
                        onClick={() => walkToFocus(node.id)}
                        className="flex items-center justify-between gap-2 rounded-lg border border-border bg-card px-3.5 py-2.5 text-left transition-colors hover:border-foreground/40 hover:bg-accent/40"
                      >
                        <div className="min-w-0">
                          <div className="truncate text-xs font-medium text-foreground">{humanizeDocTitle(node)}</div>
                          <div className="truncate font-mono text-[10px] text-muted-foreground">
                            {node.id.replace(/^docs\//, '')}
                          </div>
                        </div>
                        <ChevronRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground/60" />
                      </button>
                    ),
                  )
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* MODE 3: Broken Links & Orphans Diagnostics */}
      {subMode === 'issues' && (
        <div className="grid gap-5 lg:grid-cols-2">
          {/* Broken Links */}
          <div className="overflow-hidden rounded-lg border border-border bg-card">
            <div className="border-b border-border px-4 py-3">
              <h3 className="text-xs font-semibold text-foreground">{t('graph.brokenLinksTitle', { count: brokenEdges.length })}</h3>
              <p className="mt-0.5 text-[11px] text-muted-foreground">{t('graph.brokenLinksDesc')}</p>
            </div>
            <div className="divide-y divide-border text-xs">
              {brokenEdges.length === 0 ? (
                <div className="px-4 py-6 text-muted-foreground">{t('graph.noBrokenLinks')}</div>
              ) : (
                brokenEdges.map((e) => (
                  <div key={`${e.source}->${e.target}`} className="flex items-center justify-between gap-3 px-4 py-3">
                    <div className="min-w-0 space-y-0.5">
                      <div className="break-all font-mono text-foreground">{e.source}</div>
                      <div className="flex flex-wrap items-baseline gap-x-1 font-mono text-[11px] text-red-600 dark:text-red-400">
                        <span className="break-all">→ {e.target}</span>
                        <span className="shrink-0 whitespace-nowrap font-sans text-[10px] font-medium">
                          {t('docs.missingTag')}
                        </span>
                      </div>
                    </div>
                    <Button type="button" size="sm" variant="outline" className="h-7 shrink-0" onClick={() => onOpenDoc(e.source)}>
                      {t('graph.fixInDoc')}
                    </Button>
                  </div>
                ))
              )}
            </div>
          </div>

          {/* Orphan Docs */}
          <div className="overflow-hidden rounded-lg border border-border bg-card">
            <div className="border-b border-border px-4 py-3">
              <h3 className="text-xs font-semibold text-foreground">{t('graph.orphansTitle', { count: orphans.length })}</h3>
              <p className="mt-0.5 text-[11px] text-muted-foreground">{t('graph.orphansDesc')}</p>
            </div>
            <div className="divide-y divide-border text-xs">
              {orphans.length === 0 ? (
                <div className="px-4 py-6 text-muted-foreground">{t('graph.noOrphans')}</div>
              ) : (
                orphans.map((n) => (
                  <div key={n.id} className="flex items-center justify-between gap-3 px-4 py-3">
                    <div className="min-w-0">
                      <div className="truncate font-medium text-foreground">{humanizeDocTitle(n)}</div>
                      <div className="truncate font-mono text-[11px] text-muted-foreground">
                        {n.id} · {formatBytes(n.size)}
                      </div>
                    </div>
                    <Button type="button" size="sm" variant="outline" className="h-7 shrink-0" onClick={() => onOpenDoc(n.id)}>
                      {t('graph.open')}
                    </Button>
                  </div>
                ))
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
