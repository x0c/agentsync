import { Button, Input, Notice, Panel, Skeleton } from '@x0c/ui'
import { FolderGit2, Info, RefreshCw, X } from 'lucide-react'
import { useMemo, useState } from 'react'
import { formatRuntimeName, formatTokens } from '../api/client'
import type { InspectResponse, RuntimeInspect } from '../api/types'
import { MarkdownPreview } from '../components/MarkdownPreview'
import { useI18n } from '../i18n'

interface OverviewViewProps {
  data: InspectResponse | null
  selectedRuntime: string
  onSelectRuntime: (name: string) => void
  repoPath: string
  onChangeRepoPath: (path: string) => void
  onOpenDoc: (relPath: string) => void
  onOpenSkillsMcp: (subTab: 'skills' | 'mcp') => void
  onOpenMcpServer: (name: string) => void
  probingMcp: boolean
  onProbeMcp: () => void
}

function runtimeNeedsAttention(rt: RuntimeInspect): boolean {
  if (rt.warnings && rt.warnings.length > 0) return true
  const bad = (s?: string) => s === 'conflict' || s === 'error' || s === 'missing'
  return bad(rt.instructionStatus) || bad(rt.skillStatus) || bad(rt.mcpStatus)
}

export function OverviewView({
  data,
  selectedRuntime,
  onSelectRuntime,
  repoPath,
  onChangeRepoPath,
  onOpenDoc,
  onOpenSkillsMcp,
  onOpenMcpServer,
  probingMcp,
  onProbeMcp,
}: OverviewViewProps) {
  const { t } = useI18n()
  const [editingRepo, setEditingRepo] = useState(false)
  const [repoDraft, setRepoDraft] = useState(repoPath)

  const installedRuntimes = useMemo(
    () => (data?.runtimes ?? []).filter((rt) => rt.installed),
    [data?.runtimes],
  )

  const eff = data?.effectiveContext
  const activeSkills = useMemo(() => {
    if (!data || !eff) return []
    const allowed = new Set(eff.effectiveSkills.map((s) => s.toLowerCase()))
    return data.skills
      .filter((sk) => allowed.has(sk.name.toLowerCase()))
      .sort((a, b) => b.descriptionTokens - a.descriptionTokens)
  }, [data, eff])

  const activeMcp = useMemo(() => {
    if (!data || !eff) return []
    const allowed = new Set(eff.effectiveMcp.map((s) => s.toLowerCase()))
    const fallback = data.mcpIndexTokensPerServer || 350
    return data.mcpServers
      .filter((srv) => allowed.has(srv.name.toLowerCase()))
      .sort((a, b) => {
        const ta = a.tokensSource === 'measured' ? (a.schemaTokens ?? 0) : fallback
        const tb = b.tokensSource === 'measured' ? (b.schemaTokens ?? 0) : fallback
        return tb - ta || a.name.localeCompare(b.name)
      })
  }, [data, eff])

  if (!data) {
    return (
      <div className="flex flex-col gap-5">
        <div className="flex gap-2">
          <Skeleton className="h-8 w-24 rounded-md" />
          <Skeleton className="h-8 w-20 rounded-md" />
          <Skeleton className="h-8 w-20 rounded-md" />
        </div>
        <Skeleton className="h-32 w-full rounded-xl" />
        <div className="grid gap-5 lg:grid-cols-12">
          <Skeleton className="h-80 rounded-xl lg:col-span-7" />
          <Skeleton className="h-80 rounded-xl lg:col-span-5" />
        </div>
      </div>
    )
  }

  const runtimeLabel = formatRuntimeName(selectedRuntime || installedRuntimes[0]?.name || 'claude')
  const totalTokens = eff?.totalEstimatedTokens ?? data.sourceTokens
  const mcpPerServer = data.mcpIndexTokensPerServer || 350

  const segments = eff
    ? [
        { key: 'global', label: t('overview.segment.global'), tokens: eff.globalTokens, colorClass: 'bg-blue-500 dark:bg-blue-400' },
        ...(eff.overlayTokens > 0
          ? [{ key: 'overlay', label: t('overview.segment.overlay', { runtime: runtimeLabel }), tokens: eff.overlayTokens, colorClass: 'bg-violet-500 dark:bg-violet-400' }]
          : []),
        ...(eff.repoTokens > 0
          ? [{ key: 'repo', label: t('overview.segment.repo'), tokens: eff.repoTokens, colorClass: 'bg-cyan-500 dark:bg-cyan-400' }]
          : []),
        {
          key: 'skills',
          label: t('overview.segment.skills', { count: eff.effectiveSkills.length }),
          tokens: eff.skillsDescriptionTokens,
          colorClass: 'bg-emerald-500 dark:bg-emerald-400',
        },
        {
          key: 'mcp',
          label:
            eff.mcpLoadMode === 'deferred'
              ? t('overview.segment.mcpDeferred', { count: eff.effectiveMcp.length })
              : t('overview.segment.mcpEager', { count: eff.effectiveMcp.length }),
          tokens: eff.estimatedMcpTokens,
          colorClass: 'bg-amber-500 dark:bg-amber-400',
        },
      ].filter((s) => s.tokens > 0)
    : []

  const commitRepo = () => {
    onChangeRepoPath(repoDraft.trim())
    setEditingRepo(false)
  }

  return (
    <div className="flex flex-col gap-5">
      {/* Top Runtime Switcher + Optional Project Filter */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-1.5" role="tablist" aria-label={t('overview.installedToolsAria')}>
          {installedRuntimes.map((rt) => {
            const active = rt.name.toLowerCase() === selectedRuntime.toLowerCase()
            const warn = runtimeNeedsAttention(rt)
            return (
              <button
                key={rt.name}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => onSelectRuntime(rt.name)}
                className={`inline-flex h-8 items-center gap-1.5 rounded-md border px-3 text-xs font-medium transition-colors ${
                  active
                    ? 'border-foreground bg-foreground text-background'
                    : 'border-border bg-card text-foreground hover:bg-accent'
                }`}
              >
                <span>{formatRuntimeName(rt.name)}</span>
                {warn && (
                  <span
                    className={`h-1.5 w-1.5 rounded-full ${active ? 'bg-amber-400 dark:bg-amber-600' : 'bg-amber-500'}`}
                    title={t('overview.needsAttention')}
                  />
                )}
              </button>
            )
          })}
        </div>

        <div className="flex items-center gap-2">
          {editingRepo ? (
            <form
              className="flex items-center gap-1.5"
              onSubmit={(e) => {
                e.preventDefault()
                commitRepo()
              }}
            >
              <Input
                value={repoDraft}
                onChange={(e) => setRepoDraft(e.target.value)}
                placeholder={t('overview.repoPlaceholder')}
                className="h-8 w-56 text-xs"
                autoFocus
              />
              <Button type="submit" size="sm" className="h-8">
                {t('overview.apply')}
              </Button>
              <Button
                type="button"
                size="icon"
                variant="ghost"
                className="h-8 w-8"
                aria-label={t('overview.cancelProjectFilter')}
                onClick={() => {
                  setRepoDraft(repoPath)
                  setEditingRepo(false)
                }}
              >
                <X className="h-3.5 w-3.5" />
              </Button>
            </form>
          ) : (
            <div className="flex items-center gap-1">
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="h-8 gap-1.5 text-xs font-normal"
                onClick={() => {
                  setRepoDraft(repoPath)
                  setEditingRepo(true)
                }}
              >
                <FolderGit2 className="h-3.5 w-3.5 text-muted-foreground" />
                <span className="max-w-[200px] truncate">{repoPath ? repoPath : t('overview.globalOnly')}</span>
              </Button>
              {repoPath && (
                <Button
                  type="button"
                  size="icon"
                  variant="ghost"
                  className="h-8 w-8"
                  aria-label={t('overview.clearProjectFilter')}
                  onClick={() => onChangeRepoPath('')}
                >
                  <X className="h-3.5 w-3.5" />
                </Button>
              )}
            </div>
          )}
        </div>
      </div>

      {/* Startup Context Budget Card */}
      <Panel flush className="mb-0">
        <div className="p-5">
          <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:gap-8">
            <div className="shrink-0">
              <div className="text-xs font-medium text-muted-foreground">
                {t('overview.startupContext', { runtime: runtimeLabel })}
              </div>
              <div className="mt-1 flex items-baseline gap-1.5">
                <span className="text-3xl font-semibold tracking-tight tabular-nums">
                  {totalTokens.toLocaleString()}
                </span>
                <span className="text-sm text-muted-foreground">{t('overview.tokens')}</span>
              </div>
            </div>

            <div className="min-w-0 flex-1 space-y-2.5">
              {/* Stacked Progress Bar */}
              <div className="flex h-3 w-full gap-0.5 overflow-hidden rounded-full bg-muted">
                {segments.map((seg) => {
                  const pct = totalTokens > 0 ? Math.max((seg.tokens / totalTokens) * 100, 2) : 0
                  return (
                    <div
                      key={seg.key}
                      style={{ width: `${pct}%` }}
                      className={`${seg.colorClass} transition-all`}
                      title={t('overview.segmentTooltip', { label: seg.label, tokens: seg.tokens.toLocaleString() })}
                    />
                  )
                })}
              </div>

              {/* Legend */}
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs">
                {segments.map((seg) => (
                  <div key={seg.key} className="flex items-center gap-1.5">
                    <span className={`h-2 w-2 rounded-full ${seg.colorClass}`} />
                    <span className="text-muted-foreground">{seg.label}</span>
                    <span className="font-medium tabular-nums">{formatTokens(seg.tokens)}</span>
                  </div>
                ))}
              </div>

              {/* Explicit clarification for Startup Index Tokens & MCP Load Mode */}
              <p className="flex items-start gap-1.5 text-[11px] leading-relaxed text-muted-foreground">
                <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                <span>
                  {eff && activeMcp.length > 0 && eff.mcpLoadMode === 'deferred'
                    ? t('overview.mcpDeferredNote', {
                        runtime: runtimeLabel,
                        full: (eff.fullMcpSchemaTokens ?? eff.estimatedMcpTokens).toLocaleString(),
                      })
                    : eff && activeMcp.length > 0 && eff.mcpLoadMode === 'eager'
                      ? t('overview.mcpEagerNote', {
                          runtime: runtimeLabel,
                          full: (eff.fullMcpSchemaTokens ?? eff.estimatedMcpTokens).toLocaleString(),
                        })
                      : (
                        <>
                          {t('overview.startupIndexNotePrefix')}
                          <strong>{t('overview.startupIndexNoteBold')}</strong>
                          {t('overview.startupIndexNoteMiddle')}
                          <code className="font-mono">SKILL.md</code>
                          {t('overview.startupIndexNoteSuffix')}
                        </>
                      )}
                </span>
              </p>
            </div>
          </div>

          {eff?.warnings && eff.warnings.length > 0 && (
            <div className="mt-4 space-y-2">
              {eff.warnings.map((w) => (
                <Notice key={w} tone="warning">
                  {w}
                </Notice>
              ))}
            </div>
          )}
        </div>
      </Panel>

      {/* 60 / 40 Asymmetric Grid scoped strictly to the selected Runtime */}
      <div className="grid gap-5 lg:grid-cols-12">
        {/* Left: Active Instructions */}
        <Panel flush className="mb-0 flex flex-col lg:col-span-7">
          <div className="flex items-center justify-between border-b border-border px-5 py-3.5">
            <h2 className="text-sm font-semibold">{t('overview.activeInstructions')}</h2>
            <div className="flex items-center gap-3 text-xs">
              <button
                type="button"
                onClick={() => onOpenDoc('AGENTS.md')}
                className="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
              >
                {t('overview.editRules')}
              </button>
            </div>
          </div>
          <div className="max-h-[540px] overflow-y-auto px-5 py-4">
            {eff?.assembledInstructions ? (
              <MarkdownPreview
                content={eff.assembledInstructions}
                currentPath="AGENTS.md"
                onNavigateDoc={onOpenDoc}
              />
            ) : (
              <p className="text-sm text-muted-foreground">{t('overview.noInstructions')}</p>
            )}
          </div>
        </Panel>

        {/* Right: Enabled Capabilities (Skills & MCP for selected Runtime) */}
        <div className="flex flex-col gap-5 lg:col-span-5">
          {/* Active Skills */}
          <Panel flush className="mb-0">
            <div className="flex items-center justify-between border-b border-border px-5 py-3.5">
              <div>
                <h2 className="text-sm font-semibold">
                  {t('overview.activeSkills')}{' '}
                  <span className="font-normal text-muted-foreground">
                    ({activeSkills.length} / {data.skills.length})
                  </span>
                </h2>
                <p className="text-[11px] text-muted-foreground">{t('overview.skillsIndexSub')}</p>
              </div>
              <button
                type="button"
                onClick={() => onOpenSkillsMcp('skills')}
                className="text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
              >
                {t('overview.manage')}
              </button>
            </div>
            <div className="max-h-[260px] divide-y divide-border overflow-y-auto">
              {activeSkills.length === 0 ? (
                <div className="px-5 py-6 text-xs text-muted-foreground">
                  {t('overview.noSkillsForRuntime', { runtime: runtimeLabel })}
                </div>
              ) : (
                activeSkills.map((sk) => (
                  <button
                    key={sk.name}
                    type="button"
                    onClick={() => onOpenDoc(`skills/${sk.name}/SKILL.md`)}
                    className="flex w-full items-center justify-between gap-3 px-5 py-2.5 text-left text-xs transition-colors hover:bg-accent/50"
                  >
                    <span className="min-w-0 truncate font-medium text-foreground">{sk.name}</span>
                    <span
                      className="shrink-0 font-mono text-muted-foreground tabular-nums"
                      title={t('overview.skillTokenTooltip')}
                    >
                      {sk.descriptionTokens} {t('overview.tokens')}
                    </span>
                  </button>
                ))
              )}
            </div>
          </Panel>

          {/* Active MCP Servers */}
          <Panel flush className="mb-0">
            <div className="flex items-center justify-between gap-2 border-b border-border px-5 py-3.5">
              <div className="min-w-0">
                <h2 className="text-sm font-semibold">
                  {t('overview.activeMcp')}{' '}
                  <span className="font-normal text-muted-foreground">
                    ({activeMcp.length} / {data.mcpServers.length})
                  </span>
                </h2>
                <p className="text-[11px] text-muted-foreground">
                  {probingMcp
                    ? t('overview.mcpProbing')
                    : eff?.mcpLoadMode === 'deferred' && activeMcp.length > 0
                      ? t('overview.mcpDeferredSummary', {
                          startup: (eff.estimatedMcpTokens ?? 0).toLocaleString(),
                          full: (eff.fullMcpSchemaTokens ?? 0).toLocaleString(),
                        })
                      : activeMcp.length > 0 && activeMcp.every((s) => s.tokensSource === 'measured')
                        ? t('overview.mcpEagerSummary', {
                            startup: (eff?.estimatedMcpTokens ?? 0).toLocaleString(),
                          })
                        : activeMcp.some((s) => s.tokensSource === 'measured')
                          ? t('overview.mcpMeasuredPartial', {
                              measured: activeMcp.filter((s) => s.tokensSource === 'measured').length,
                              total: activeMcp.length,
                              fallback: mcpPerServer,
                            })
                          : t('overview.mcpIndexSub', { tokens: mcpPerServer })}
                </p>
              </div>
              <div className="flex shrink-0 items-center gap-2">
                {data.mcpServers.length > 0 && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="h-7 w-7 text-muted-foreground hover:text-foreground"
                    disabled={probingMcp}
                    aria-label={t('overview.probeMcpAria')}
                    title={t('overview.probeMcpAria')}
                    onClick={onProbeMcp}
                  >
                    <RefreshCw className={`h-3.5 w-3.5 ${probingMcp ? 'animate-spin' : ''}`} />
                  </Button>
                )}
                <button
                  type="button"
                  onClick={() => onOpenSkillsMcp('mcp')}
                  className="text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
                >
                  {t('overview.manage')}
                </button>
              </div>
            </div>
            <div className="max-h-[220px] divide-y divide-border overflow-y-auto">
              {activeMcp.length === 0 ? (
                <div className="px-5 py-6 text-xs text-muted-foreground">
                  {t('overview.noMcpForRuntime', { runtime: runtimeLabel })}
                </div>
              ) : (
                activeMcp.map((srv) => (
                  <button
                    key={srv.name}
                    type="button"
                    onClick={() => onOpenMcpServer(srv.name)}
                    className="flex w-full items-center justify-between gap-3 px-5 py-2.5 text-left text-xs transition-colors hover:bg-accent/50"
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <span className="truncate font-medium text-foreground">{srv.name}</span>
                      <span className="shrink-0 font-mono text-[10px] text-muted-foreground/75">
                        {srv.transport || 'stdio'}
                      </span>
                    </span>
                    {srv.tokensSource === 'measured' ? (
                      eff?.mcpLoadMode === 'deferred' ? (
                        <span className="shrink-0 font-mono text-muted-foreground tabular-nums">
                          <span>
                            {t('overview.mcpDeferredRow', {
                              count: srv.toolCount ?? 0,
                              deferred: (srv.deferredTokens ?? 0).toLocaleString(),
                            })}
                          </span>
                          <span className="ml-1 text-[11px] text-muted-foreground/70">
                            {t('overview.mcpFullHint', { full: formatTokens(srv.schemaTokens ?? 0) })}
                          </span>
                        </span>
                      ) : (
                        <span className="shrink-0 font-mono text-muted-foreground tabular-nums">
                          {t('overview.mcpToolCountTokens', {
                            count: srv.toolCount ?? 0,
                            tokens: (srv.schemaTokens ?? 0).toLocaleString(),
                          })}
                        </span>
                      )
                    ) : (
                      <span
                        className="shrink-0 font-mono text-muted-foreground/80 tabular-nums"
                        title={srv.probeError || undefined}
                      >
                        {t('overview.mcpEstimatedTokens', {
                          tokens: eff?.mcpLoadMode === 'deferred' ? 40 : mcpPerServer,
                        })}
                      </span>
                    )}
                  </button>
                ))
              )}
            </div>
          </Panel>
        </div>
      </div>
    </div>
  )
}
