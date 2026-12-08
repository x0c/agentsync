import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  Badge,
  Button,
  FilterBar,
  FilterSelect,
  LoadingButton,
  Panel,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  Skeleton,
  Switch,
  Tabs,
  TabsList,
  TabsTrigger,
  toast,
} from '@x0c/ui'
import { ChevronRight, FileCode2, Info, Pencil, RefreshCw, Trash2 } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { api, applyPolicyToggle, applyPolicyToggleAll, clonePolicy, formatBytes, formatRuntimeName } from '../api/client'
import type { InspectResponse, MCPServerInspect, SkillInspect, SyncPolicy } from '../api/types'
import { useI18n } from '../i18n'

interface SkillsMcpViewProps {
  data: InspectResponse | null
  subTab: 'skills' | 'mcp'
  onSubTabChange: (sub: 'skills' | 'mcp') => void
  onPolicyUpdated: (policy: SyncPolicy) => void
  onRefresh: () => void
  onOpenDoc: (relPath: string) => void
  probingMcp: boolean
  onProbeMcp: (name?: string) => void
  initialMcpName?: string | null
  onClearInitialMcp?: () => void
}

type PendingDelete =
  | { kind: 'skill'; name: string; managedOwner?: string }
  | { kind: 'mcp'; name: string; transport?: string }
  | null

function isDenied(deniedList: string[] | undefined, rtName: string): boolean {
  if (!deniedList) return false
  return deniedList.some((d) => d.toLowerCase() === rtName.toLowerCase())
}

export function SkillsMcpView({
  data,
  subTab,
  onSubTabChange,
  onPolicyUpdated,
  onRefresh,
  onOpenDoc,
  probingMcp,
  onProbeMcp,
  initialMcpName,
  onClearInitialMcp,
}: SkillsMcpViewProps) {
  const { t } = useI18n()
  const [query, setQuery] = useState('')
  const [runtimeFilter, setRuntimeFilter] = useState('__all__')
  const [pendingKeys, setPendingKeys] = useState<Set<string>>(new Set())
  const [selectedSkill, setSelectedSkill] = useState<SkillInspect | null>(null)
  const [selectedMcp, setSelectedMcp] = useState<MCPServerInspect | null>(null)
  const [pendingDelete, setPendingDelete] = useState<PendingDelete>(null)
  const [deleting, setDeleting] = useState(false)
  const deletingRef = useRef(false)
  const policyRef = useRef<SyncPolicy | null>(data?.policy ?? null)
  policyRef.current = data?.policy ?? null

  useEffect(() => {
    if (!initialMcpName || !data) return
    const match = data.mcpServers.find((m) => m.name.toLowerCase() === initialMcpName.toLowerCase())
    if (match) {
      setSelectedMcp(match)
    }
    onClearInitialMcp?.()
  }, [data, initialMcpName, onClearInitialMcp])

  const installedRuntimes = useMemo(
    () => (data?.runtimes ?? []).filter((r) => r.installed),
    [data?.runtimes],
  )

  const skillRuntimes = useMemo(() => {
    const matching = installedRuntimes.filter((r) => Boolean(r.skillPath))
    return matching.length > 0 ? matching : installedRuntimes
  }, [installedRuntimes])

  const mcpRuntimes = useMemo(() => {
    const matching = installedRuntimes.filter((r) => Boolean(r.mcpPath))
    return matching.length > 0 ? matching : installedRuntimes
  }, [installedRuntimes])

  const activeRuntimes = subTab === 'skills' ? skillRuntimes : mcpRuntimes

  const singleRuntime = useMemo(() => {
    if (runtimeFilter === '__all__') return null
    return activeRuntimes.find((rt) => rt.name.toLowerCase() === runtimeFilter.toLowerCase()) ?? null
  }, [activeRuntimes, runtimeFilter])

  const filteredSkills = useMemo(() => {
    const q = query.trim().toLowerCase()
    return (data?.skills ?? []).filter((sk) => {
      if (!q) return true
      return (
        sk.name.toLowerCase().includes(q) ||
        (sk.description ?? '').toLowerCase().includes(q) ||
        (sk.managedOwner ?? '').toLowerCase().includes(q)
      )
    })
  }, [data?.skills, query])

  const filteredMcp = useMemo(() => {
    const q = query.trim().toLowerCase()
    return (data?.mcpServers ?? []).filter((srv) => {
      if (!q) return true
      return (
        srv.name.toLowerCase().includes(q) ||
        (srv.command ?? '').toLowerCase().includes(q) ||
        (srv.url ?? '').toLowerCase().includes(q)
      )
    })
  }, [data?.mcpServers, query])

  const handleToggle = async (
    kind: 'skills' | 'mcp',
    itemName: string,
    runtimeName: string,
    nextEnabled: boolean,
  ) => {
    if (!data) return
    const key = `${kind}:${itemName}:${runtimeName}`
    if (pendingKeys.has(key)) return

    const currentPolicy = policyRef.current ?? data.policy
    const nextPolicy = applyPolicyToggle(currentPolicy, kind, itemName, runtimeName, nextEnabled)
    setPendingKeys((prev) => new Set(prev).add(key))
    try {
      await api.savePolicy(nextPolicy)
      policyRef.current = nextPolicy
      onPolicyUpdated(nextPolicy)
      const rtLabel = formatRuntimeName(runtimeName)
      toast(
        nextEnabled
          ? t('skillsMcp.toastEnabled', { item: itemName, runtime: rtLabel })
          : t('skillsMcp.toastDisabled', { item: itemName, runtime: rtLabel }),
        {
          duration: 5000,
          action: {
            label: t('skillsMcp.undo'),
            onClick: () => {
              const base = policyRef.current ?? nextPolicy
              const reverted = applyPolicyToggle(base, kind, itemName, runtimeName, !nextEnabled)
              api
                .savePolicy(reverted)
                .then(() => {
                  policyRef.current = reverted
                  onPolicyUpdated(reverted)
                })
                .catch((err) => {
                  toast.error(err instanceof Error ? err.message : t('skillsMcp.undoFailed'))
                })
            },
          },
        },
      )
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('skillsMcp.policyUpdateFailed'))
    } finally {
      setPendingKeys((prev) => {
        const copy = new Set(prev)
        copy.delete(key)
        return copy
      })
    }
  }

  const isItemAnyPending = (kind: 'skills' | 'mcp', itemName: string) => {
    const prefix = `${kind}:${itemName}:`
    for (const k of pendingKeys) {
      if (k.startsWith(prefix)) return true
    }
    return false
  }

  const handleToggleAll = async (kind: 'skills' | 'mcp', itemName: string, nextEnabled: boolean) => {
    const targetRuntimes = kind === 'skills' ? skillRuntimes : mcpRuntimes
    if (!data || targetRuntimes.length === 0) return
    if (isItemAnyPending(kind, itemName)) return
    const batchKey = `${kind}:${itemName}:__all__`
    const currentPolicy = policyRef.current ?? data.policy
    const prevPolicy = clonePolicy(currentPolicy)
    const runtimeNames = targetRuntimes.map((rt) => rt.name)
    const prevEnabledByRuntime = runtimeNames.map((rt) => {
      const targetDeny = prevPolicy[kind]?.targets?.[rt]?.deny
      return { rt, enabled: !isDenied(targetDeny, itemName) }
    })
    const nextPolicy = applyPolicyToggleAll(currentPolicy, kind, itemName, runtimeNames, nextEnabled)

    setPendingKeys((prev) => new Set(prev).add(batchKey))
    try {
      await api.savePolicy(nextPolicy)
      policyRef.current = nextPolicy
      onPolicyUpdated(nextPolicy)
      toast(
        nextEnabled
          ? t('skillsMcp.toastEnabledAll', { item: itemName })
          : t('skillsMcp.toastDisabledAll', { item: itemName }),
        {
          duration: 5000,
          action: {
            label: t('skillsMcp.undo'),
            onClick: () => {
              let reverted = clonePolicy(policyRef.current ?? nextPolicy)
              for (const entry of prevEnabledByRuntime) {
                reverted = applyPolicyToggle(reverted, kind, itemName, entry.rt, entry.enabled)
              }
              api
                .savePolicy(reverted)
                .then(() => {
                  policyRef.current = reverted
                  onPolicyUpdated(reverted)
                })
                .catch((err) => {
                  toast.error(err instanceof Error ? err.message : t('skillsMcp.undoFailed'))
                })
            },
          },
        },
      )
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('skillsMcp.policyUpdateFailed'))
    } finally {
      setPendingKeys((prev) => {
        const copy = new Set(prev)
        copy.delete(batchKey)
        return copy
      })
    }
  }

  const handleConfirmDelete = async () => {
    if (!pendingDelete || deletingRef.current) return
    deletingRef.current = true
    setDeleting(true)
    const target = pendingDelete
    try {
      const res =
        target.kind === 'skill'
          ? await api.deleteSkill(target.name)
          : await api.deleteMcp(target.name)
      if (target.kind === 'skill' && selectedSkill?.name === target.name) {
        setSelectedSkill(null)
      }
      if (target.kind === 'mcp' && selectedMcp?.name === target.name) {
        setSelectedMcp(null)
      }
      setPendingDelete(null)
      onRefresh()
      if (target.kind === 'skill') {
        toast.success(
          res.backupStamp
            ? t('skillsMcp.deletedSkillBackup', { name: target.name })
            : t('skillsMcp.deletedSkill', { name: target.name }),
        )
      } else {
        toast.success(
          res.backupStamp
            ? t('skillsMcp.deletedMcpBackup', { name: target.name })
            : t('skillsMcp.deletedMcp', { name: target.name }),
        )
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('skillsMcp.deleteFailed', { name: target.name }))
    } finally {
      deletingRef.current = false
      setDeleting(false)
    }
  }

  if (!data) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton className="h-9 w-56" />
        <Skeleton className="h-80 w-full rounded-xl" />
      </div>
    )
  }

  const mcpPerServer = data.mcpIndexTokensPerServer || 350
  const activeSkillDetail = selectedSkill
    ? data.skills.find((s) => s.name === selectedSkill.name) ?? selectedSkill
    : null
  const activeMcpDetail = selectedMcp
    ? data.mcpServers.find((m) => m.name === selectedMcp.name) ?? selectedMcp
    : null

  const renderAvailability = (kind: 'skills' | 'mcp', deniedRuntimes: string[] | undefined) => {
    const targetRuntimes = kind === 'skills' ? skillRuntimes : mcpRuntimes
    const totalTools = targetRuntimes.length
    const deniedInstalled = targetRuntimes.filter((rt) => isDenied(deniedRuntimes, rt.name))
    const enabledCount = totalTools - deniedInstalled.length
    if (deniedInstalled.length === 0) {
      return <span className="text-muted-foreground">{t('skillsMcp.allToolsCount', { count: totalTools })}</span>
    }
    const hiddenPreview = deniedInstalled
      .slice(0, 2)
      .map((r) => formatRuntimeName(r.name))
      .join(', ')
    const extra = deniedInstalled.length > 2 ? ` +${deniedInstalled.length - 2}` : ''
    return (
      <div className="flex items-center justify-end gap-2">
        <span className="hidden text-[11px] text-muted-foreground sm:inline">
          {t('skillsMcp.offFor', { list: `${hiddenPreview}${extra}` })}
        </span>
        <Badge variant="outline" className="font-mono text-[11px] font-normal tabular-nums">
          {enabledCount} / {totalTools}
        </Badge>
      </div>
    )
  }

  const renderPerToolControls = (kind: 'skills' | 'mcp', itemName: string, deniedRuntimes: string[] | undefined) => {
    const targetRuntimes = kind === 'skills' ? skillRuntimes : mcpRuntimes
    const enabledCount = targetRuntimes.filter((rt) => !isDenied(deniedRuntimes, rt.name)).length
    const allEnabled = targetRuntimes.length > 0 && enabledCount === targetRuntimes.length
    const itemBusy = isItemAnyPending(kind, itemName)
    const batchBusy = pendingKeys.has(`${kind}:${itemName}:__all__`)

    return (
      <div className="space-y-2">
        <div className="text-xs font-medium text-muted-foreground">{t('skillsMcp.enabledPerTool')}</div>
        <div className="overflow-hidden divide-y divide-border rounded-lg border border-border">
          {targetRuntimes.length > 1 && (
            <div className="flex items-center justify-between bg-muted/35 px-3 py-2.5 text-xs">
              <div className="flex items-center gap-1.5">
                <span className="font-medium text-foreground">{t('skillsMcp.allTools')}</span>
                <span className="font-mono text-[11px] text-muted-foreground tabular-nums">
                  ({enabledCount} / {targetRuntimes.length})
                </span>
              </div>
              <Switch
                checked={allEnabled}
                disabled={itemBusy}
                aria-label={t('skillsMcp.toggleAllAria', { item: itemName })}
                onCheckedChange={(checked) => handleToggleAll(kind, itemName, checked)}
              />
            </div>
          )}
          {targetRuntimes.map((rt) => {
            const enabled = !isDenied(deniedRuntimes, rt.name)
            const key = `${kind}:${itemName}:${rt.name}`
            return (
              <div key={rt.name} className="flex items-center justify-between px-3 py-2 text-xs">
                <span>{formatRuntimeName(rt.name)}</span>
                <Switch
                  checked={enabled}
                  disabled={batchBusy || pendingKeys.has(key)}
                  aria-label={t('skillsMcp.toggleAria', {
                    item: itemName,
                    runtime: formatRuntimeName(rt.name),
                  })}
                  onCheckedChange={(checked) => handleToggle(kind, itemName, rt.name, checked)}
                />
              </div>
            )
          })}
        </div>
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Tabs value={subTab} onValueChange={(v) => onSubTabChange(v as 'skills' | 'mcp')}>
          <TabsList>
            <TabsTrigger value="skills">{t('skillsMcp.tab.skills', { count: data.skills.length })}</TabsTrigger>
            <TabsTrigger value="mcp">{t('skillsMcp.tab.mcp', { count: data.mcpServers.length })}</TabsTrigger>
          </TabsList>
        </Tabs>

        <FilterBar
          className="w-full flex-col items-stretch lg:w-auto lg:flex-1 lg:flex-row lg:items-center lg:justify-end"
          searchValue={query}
          onSearchChange={setQuery}
          searchPlaceholder={subTab === 'skills' ? t('skillsMcp.filterSkills') : t('skillsMcp.filterMcp')}
          searchInputClassName="w-full min-w-[160px] lg:w-56"
          right={
            <div className="flex w-full items-center justify-end gap-2 lg:w-auto">
              {subTab === 'mcp' && data.mcpServers.length > 0 && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-8 shrink-0 gap-1.5 text-xs"
                  disabled={probingMcp}
                  onClick={() => onProbeMcp()}
                >
                  <RefreshCw className={`h-3.5 w-3.5 ${probingMcp ? 'animate-spin' : ''}`} />
                  <span>{probingMcp ? t('skillsMcp.probing') : t('skillsMcp.probeAll')}</span>
                </Button>
              )}
              <FilterSelect
                value={runtimeFilter}
                onValueChange={setRuntimeFilter}
                options={[
                  { value: '__all__', label: t('skillsMcp.allTools') },
                  ...activeRuntimes.map((rt) => ({ value: rt.name, label: formatRuntimeName(rt.name) })),
                ]}
                className="w-36 shrink-0 sm:w-40"
              />
            </div>
          }
        />
      </div>

      {/* Explicit startup index token clarification */}
      <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
        <Info className="h-3.5 w-3.5 shrink-0" />
        <span>
          {subTab === 'skills'
            ? t('skillsMcp.skillsInfo')
            : t('skillsMcp.mcpInfo', { tokens: mcpPerServer })}
        </span>
      </p>

      {/* Clean, calm list — single inline switch when filtered to 1 tool, concise summary otherwise */}
      <Panel flush className="mb-0 overflow-hidden">
        <div className="overflow-x-auto">
          {subTab === 'skills' ? (
            <table className="w-full table-fixed border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-border bg-muted/40 text-muted-foreground">
                  <th className="py-2.5 pl-3.5 pr-2 font-medium sm:pl-5 sm:pr-3">{t('skillsMcp.col.skill')}</th>
                  <th className="hidden w-28 px-3 py-2.5 font-medium whitespace-nowrap lg:table-cell" title={t('skillsMcp.col.startupIndexSkillTitle')}>
                    {t('skillsMcp.col.startupIndex')}
                  </th>
                  <th className="w-36 py-2.5 pl-2 pr-3.5 text-right font-medium whitespace-nowrap sm:w-52 sm:pl-3 sm:pr-5">
                    {singleRuntime ? formatRuntimeName(singleRuntime.name) : t('skillsMcp.col.availability')}
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {filteredSkills.length === 0 ? (
                  <tr>
                    <td colSpan={3} className="px-5 py-8 text-center text-muted-foreground">
                      {t('skillsMcp.emptySkills')}
                    </td>
                  </tr>
                ) : (
                  filteredSkills.map((sk) => (
                    <tr
                      key={sk.name}
                      onClick={() => setSelectedSkill(sk)}
                      className="group cursor-pointer transition-colors hover:bg-accent/40"
                    >
                      <td className="min-w-0 py-3 pl-3.5 pr-2 sm:pl-5 sm:pr-3">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            setSelectedSkill(sk)
                          }}
                          className="block w-full min-w-0 rounded-sm text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        >
                          <div className="flex items-center gap-2">
                            <span className="truncate font-medium text-foreground">{sk.name}</span>
                            {sk.managedOwner && (
                              <Badge variant="outline" className="shrink-0 text-[10px] font-normal">
                                {sk.managedOwner}
                              </Badge>
                            )}
                          </div>
                          {sk.description && (
                            <div className="mt-0.5 truncate text-[11px] text-muted-foreground">{sk.description}</div>
                          )}
                          <div className="mt-0.5 font-mono text-[10px] text-muted-foreground tabular-nums lg:hidden">
                            {sk.descriptionTokens} {t('overview.tokens')}
                          </div>
                        </button>
                      </td>
                      <td className="hidden px-3 py-3 font-mono text-muted-foreground tabular-nums whitespace-nowrap lg:table-cell">
                        {sk.descriptionTokens} {t('overview.tokens')}
                      </td>
                      <td
                        className="py-3 pl-2 pr-3.5 text-right whitespace-nowrap sm:pl-3 sm:pr-5"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <div className="inline-flex items-center justify-end gap-1 sm:gap-2">
                          {singleRuntime ? (
                            <Switch
                              checked={!isDenied(sk.deniedRuntimes, singleRuntime.name)}
                              disabled={pendingKeys.has(`skills:${sk.name}:${singleRuntime.name}`)}
                              aria-label={t('skillsMcp.toggleAria', {
                                item: sk.name,
                                runtime: formatRuntimeName(singleRuntime.name),
                              })}
                              onCheckedChange={(checked) =>
                                handleToggle('skills', sk.name, singleRuntime.name, checked)
                              }
                            />
                          ) : (
                            <button
                              type="button"
                              onClick={() => setSelectedSkill(sk)}
                              className="inline-flex items-center gap-1.5 rounded-sm text-right focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                            >
                              {renderAvailability('skills', sk.deniedRuntimes)}
                              <ChevronRight className="h-3.5 w-3.5 text-muted-foreground" />
                            </button>
                          )}
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7 text-muted-foreground transition-opacity hover:bg-destructive/10 hover:text-destructive focus-visible:opacity-100 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover:opacity-100 [@media(hover:hover)]:group-focus-within:opacity-100"
                            aria-label={t('skillsMcp.deleteSkillAria', { name: sk.name })}
                            title={t('skillsMcp.deleteTitle', { name: sk.name })}
                            onClick={() =>
                              setPendingDelete({
                                kind: 'skill',
                                name: sk.name,
                                managedOwner: sk.managedOwner,
                              })
                            }
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </Button>
                        </div>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          ) : (
            <table className="w-full table-fixed border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-border bg-muted/40 text-muted-foreground">
                  <th className="py-2.5 pl-3.5 pr-2 font-medium sm:pl-5 sm:pr-3">{t('skillsMcp.col.mcpServer')}</th>
                  <th className="hidden w-24 px-3 py-2.5 font-medium whitespace-nowrap xl:table-cell">{t('skillsMcp.col.transport')}</th>
                  <th className="hidden w-48 px-3 py-2.5 font-medium whitespace-nowrap lg:table-cell" title={t('skillsMcp.col.startupIndexMcpTitle')}>
                    {t('skillsMcp.col.startupIndex')}
                  </th>
                  <th className="w-36 py-2.5 pl-2 pr-3.5 text-right font-medium whitespace-nowrap sm:w-48 sm:pl-3 sm:pr-5">
                    {singleRuntime ? formatRuntimeName(singleRuntime.name) : t('skillsMcp.col.availability')}
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {filteredMcp.length === 0 ? (
                  <tr>
                    <td colSpan={4} className="px-5 py-8 text-center text-muted-foreground">
                      {t('skillsMcp.emptyMcp')}
                    </td>
                  </tr>
                ) : (
                  filteredMcp.map((srv) => (
                    <tr
                      key={srv.name}
                      onClick={() => setSelectedMcp(srv)}
                      className="group cursor-pointer transition-colors hover:bg-accent/40"
                    >
                      <td className="min-w-0 py-3 pl-3.5 pr-2 sm:pl-5 sm:pr-3">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            setSelectedMcp(srv)
                          }}
                          className="block w-full min-w-0 rounded-sm text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        >
                          <div className="truncate font-medium text-foreground">{srv.name}</div>
                          <div className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">
                            {srv.url || [srv.command, ...(srv.args ?? [])].filter(Boolean).join(' ') || '—'}
                          </div>
                          <div className="mt-0.5 flex flex-wrap items-center gap-x-1.5 font-mono text-[10px] text-muted-foreground tabular-nums lg:hidden">
                            <span>{srv.transport || 'stdio'}</span>
                            <span>·</span>
                            <span>
                              {srv.tokensSource === 'measured'
                                ? `${(srv.schemaTokens ?? 0).toLocaleString()} ${t('overview.tokens')}`
                                : `~${mcpPerServer} ${t('overview.tokens')}`}
                            </span>
                          </div>
                        </button>
                      </td>
                      <td className="hidden px-3 py-3 font-mono text-muted-foreground whitespace-nowrap xl:table-cell">
                        {srv.transport || 'stdio'}
                      </td>
                      <td className="hidden px-3 py-3 font-mono text-muted-foreground tabular-nums whitespace-nowrap lg:table-cell">
                        {srv.tokensSource === 'measured' ? (
                          <div className="flex items-center gap-1.5">
                            <span className="text-foreground">{(srv.schemaTokens ?? 0).toLocaleString()} {t('overview.tokens')}</span>
                            <span className="text-[11px] text-muted-foreground">· {t('skillsMcp.toolsCount', { count: srv.toolCount ?? 0 })}</span>
                          </div>
                        ) : (
                          <div className="flex items-center gap-1.5" title={srv.probeError || undefined}>
                            <span>~{mcpPerServer} {t('overview.tokens')}</span>
                            <span className="text-[11px] text-muted-foreground">
                              ({srv.tokensSource === 'error' ? t('skillsMcp.probeFailedTag') : t('skillsMcp.estimatedTag')})
                            </span>
                          </div>
                        )}
                      </td>
                      <td
                        className="py-3 pl-2 pr-3.5 text-right whitespace-nowrap sm:pl-3 sm:pr-5"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <div className="inline-flex items-center justify-end gap-1 sm:gap-2">
                          {singleRuntime ? (
                            <Switch
                              checked={!isDenied(srv.deniedRuntimes, singleRuntime.name)}
                              disabled={pendingKeys.has(`mcp:${srv.name}:${singleRuntime.name}`)}
                              aria-label={t('skillsMcp.toggleAria', {
                                item: srv.name,
                                runtime: formatRuntimeName(singleRuntime.name),
                              })}
                              onCheckedChange={(checked) =>
                                handleToggle('mcp', srv.name, singleRuntime.name, checked)
                              }
                            />
                          ) : (
                            <button
                              type="button"
                              onClick={() => setSelectedMcp(srv)}
                              className="inline-flex items-center gap-1.5 rounded-sm text-right focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                            >
                              {renderAvailability('mcp', srv.deniedRuntimes)}
                              <ChevronRight className="h-3.5 w-3.5 text-muted-foreground" />
                            </button>
                          )}
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7 text-muted-foreground transition-opacity hover:bg-destructive/10 hover:text-destructive focus-visible:opacity-100 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover:opacity-100 [@media(hover:hover)]:group-focus-within:opacity-100"
                            aria-label={t('skillsMcp.deleteMcpAria', { name: srv.name })}
                            title={t('skillsMcp.deleteTitle', { name: srv.name })}
                            onClick={() =>
                              setPendingDelete({
                                kind: 'mcp',
                                name: srv.name,
                                transport: srv.transport,
                              })
                            }
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </Button>
                        </div>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          )}
        </div>
      </Panel>

      {/* Skill Inspector Overlay Sheet */}
      <Sheet open={!!activeSkillDetail} onOpenChange={(open) => !open && setSelectedSkill(null)}>
        <SheetContent className="flex flex-col gap-0 overflow-hidden p-0 sm:max-w-md">
          {activeSkillDetail && (
            <>
              <SheetHeader className="shrink-0 border-b border-border px-6 py-5 pr-12">
                <SheetTitle>{activeSkillDetail.name}</SheetTitle>
                <SheetDescription className="leading-relaxed">
                  {activeSkillDetail.description || t('skillsMcp.noDescription')}
                </SheetDescription>
              </SheetHeader>

              <div className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto px-6 py-5">
                <div className="grid grid-cols-2 gap-3 rounded-lg border border-border bg-muted/30 p-3 text-xs">
                  <div>
                    <div className="text-muted-foreground">{t('skillsMcp.col.startupIndex')}</div>
                    <div className="mt-0.5 font-mono font-semibold">
                      {activeSkillDetail.descriptionTokens} {t('overview.tokens')}
                    </div>
                  </div>
                  <div>
                    <div className="text-muted-foreground">{t('skillsMcp.fullSkillSize')}</div>
                    <div className="mt-0.5 font-mono font-semibold">{formatBytes(activeSkillDetail.totalBytes)}</div>
                  </div>
                </div>

                <div className="space-y-2">
                  <div className="text-xs font-medium text-muted-foreground">{t('skillsMcp.files')}</div>
                  <div className="flex flex-wrap gap-1.5">
                    <Badge variant="outline" className="gap-1 font-mono text-[11px]">
                      <FileCode2 className="h-3 w-3" />
                      SKILL.md
                    </Badge>
                    {activeSkillDetail.hasReferences && (
                      <Badge variant="outline" className="font-mono text-[11px]">
                        references/
                      </Badge>
                    )}
                    {activeSkillDetail.hasScripts && (
                      <Badge variant="outline" className="font-mono text-[11px]">
                        scripts/
                      </Badge>
                    )}
                    {activeSkillDetail.hasAssets && (
                      <Badge variant="outline" className="font-mono text-[11px]">
                        assets/
                      </Badge>
                    )}
                  </div>
                </div>

                {renderPerToolControls('skills', activeSkillDetail.name, activeSkillDetail.deniedRuntimes)}
              </div>

              <div className="mt-auto flex items-center gap-2 border-t border-border px-6 py-4">
                <Button
                  className="flex-1 gap-1.5"
                  onClick={() => {
                    const target = `skills/${activeSkillDetail.name}/SKILL.md`
                    setSelectedSkill(null)
                    onOpenDoc(target)
                  }}
                >
                  <Pencil className="h-3.5 w-3.5" />
                  {t('skillsMcp.openSkillMd')}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  className="gap-1.5 border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive"
                  onClick={() =>
                    setPendingDelete({
                      kind: 'skill',
                      name: activeSkillDetail.name,
                      managedOwner: activeSkillDetail.managedOwner,
                    })
                  }
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  {t('skillsMcp.delete')}
                </Button>
              </div>
            </>
          )}
        </SheetContent>
      </Sheet>

      {/* MCP Server Inspector Overlay Sheet */}
      <Sheet open={!!activeMcpDetail} onOpenChange={(open) => !open && setSelectedMcp(null)}>
        <SheetContent className="flex flex-col gap-0 overflow-hidden p-0 sm:max-w-md">
          {activeMcpDetail && (
            <>
              <SheetHeader className="shrink-0 border-b border-border px-6 py-5 pr-12">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <SheetTitle>{activeMcpDetail.name}</SheetTitle>
                    <SheetDescription>
                      {activeMcpDetail.tokensSource === 'measured'
                        ? t('skillsMcp.mcpSheetDescMeasured', {
                            transport: activeMcpDetail.transport || 'stdio',
                            count: activeMcpDetail.toolCount ?? 0,
                            tokens: (activeMcpDetail.schemaTokens ?? 0).toLocaleString(),
                          })
                        : t('skillsMcp.mcpSheetDesc', {
                            transport: activeMcpDetail.transport || 'stdio',
                            tokens: mcpPerServer,
                          })}
                    </SheetDescription>
                  </div>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="h-7 shrink-0 gap-1.5 px-2.5 text-xs"
                    disabled={probingMcp}
                    onClick={() => onProbeMcp(activeMcpDetail.name)}
                  >
                    <RefreshCw className={`h-3 w-3 ${probingMcp ? 'animate-spin' : ''}`} />
                    {t('skillsMcp.reprobe')}
                  </Button>
                </div>
              </SheetHeader>

              <div className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto px-6 py-5">
                <div className="grid grid-cols-2 gap-3 rounded-lg border border-border bg-muted/30 p-3 text-xs">
                  <div>
                    <div className="text-muted-foreground">{t('skillsMcp.fullSchemaCol')}</div>
                    <div className="mt-0.5 font-mono font-semibold tabular-nums">
                      {activeMcpDetail.tokensSource === 'measured'
                        ? `${(activeMcpDetail.schemaTokens ?? 0).toLocaleString()} ${t('overview.tokens')}`
                        : `~${mcpPerServer} ${t('overview.tokens')} (${t('skillsMcp.estimatedTag')})`}
                    </div>
                  </div>
                  <div>
                    <div className="text-muted-foreground">{t('skillsMcp.toolsCol')}</div>
                    <div className="mt-0.5 font-mono font-semibold tabular-nums">
                      {activeMcpDetail.tokensSource === 'measured'
                        ? `~${(activeMcpDetail.deferredTokens ?? 0).toLocaleString()} ${t('overview.tokens')} · ${activeMcpDetail.toolCount ?? 0}`
                        : t('skillsMcp.notProbed')}
                    </div>
                  </div>
                </div>

                {activeMcpDetail.tokensSource === 'error' && activeMcpDetail.probeError && (
                  <div className="rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-muted-foreground">
                    {activeMcpDetail.probeError}
                  </div>
                )}

                {activeMcpDetail.tools && activeMcpDetail.tools.length > 0 && (
                  <div className="space-y-2">
                    <div className="text-xs font-medium text-muted-foreground">
                      {t('skillsMcp.includedTools', { count: activeMcpDetail.tools.length })}
                    </div>
                    <div className="max-h-52 divide-y divide-border overflow-y-auto rounded-lg border border-border">
                      {activeMcpDetail.tools.map((tool) => (
                        <div key={tool.name} className="flex items-center justify-between gap-3 px-3 py-2 text-xs">
                          <span className="min-w-0 truncate font-mono text-foreground" title={tool.description || tool.name}>
                            {tool.name}
                          </span>
                          <span className="shrink-0 font-mono text-muted-foreground tabular-nums">
                            {tool.tokens.toLocaleString()} {t('overview.tokens')}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
                <div className="space-y-3 text-xs">
                  {activeMcpDetail.url && (
                    <div>
                      <div className="text-muted-foreground">{t('skillsMcp.endpointRedacted')}</div>
                      <div className="mt-1 break-all rounded-md border border-border bg-muted/40 p-2 font-mono">
                        {activeMcpDetail.url}
                      </div>
                    </div>
                  )}
                  {activeMcpDetail.command && (
                    <div>
                      <div className="text-muted-foreground">{t('skillsMcp.command')}</div>
                      <div className="mt-1 break-all rounded-md border border-border bg-muted/40 p-2 font-mono">
                        {[activeMcpDetail.command, ...(activeMcpDetail.args ?? [])].join(' ')}
                      </div>
                    </div>
                  )}
                  {activeMcpDetail.envKeys && activeMcpDetail.envKeys.length > 0 && (
                    <div>
                      <div className="text-muted-foreground">{t('skillsMcp.envKeysRedacted')}</div>
                      <div className="mt-1 flex flex-wrap gap-1.5">
                        {activeMcpDetail.envKeys.map((k) => (
                          <Badge key={k} variant="outline" className="font-mono text-[11px]">
                            {k}
                          </Badge>
                        ))}
                      </div>
                    </div>
                  )}
                  {activeMcpDetail.headerKeys && activeMcpDetail.headerKeys.length > 0 && (
                    <div>
                      <div className="text-muted-foreground">{t('skillsMcp.headerKeysRedacted')}</div>
                      <div className="mt-1 flex flex-wrap gap-1.5">
                        {activeMcpDetail.headerKeys.map((k) => (
                          <Badge key={k} variant="outline" className="font-mono text-[11px]">
                            {k}
                          </Badge>
                        ))}
                      </div>
                    </div>
                  )}
                </div>

                {renderPerToolControls('mcp', activeMcpDetail.name, activeMcpDetail.deniedRuntimes)}
              </div>

              <div className="mt-auto flex items-center justify-end border-t border-border px-6 py-4">
                <Button
                  type="button"
                  variant="outline"
                  className="gap-1.5 border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive"
                  onClick={() =>
                    setPendingDelete({
                      kind: 'mcp',
                      name: activeMcpDetail.name,
                      transport: activeMcpDetail.transport,
                    })
                  }
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  {t('skillsMcp.deleteServer')}
                </Button>
              </div>
            </>
          )}
        </SheetContent>
      </Sheet>

      {/* Protective Secondary Confirmation Dialog */}
      <AlertDialog
        open={!!pendingDelete}
        onOpenChange={(open) => {
          if (!open && !deletingRef.current) {
            setPendingDelete(null)
          }
        }}
      >
        <AlertDialogContent>
          {pendingDelete && (
            <>
              <AlertDialogHeader>
                <AlertDialogTitle>
                  {pendingDelete.kind === 'skill'
                    ? t('skillsMcp.deleteSkillConfirmTitle', { name: pendingDelete.name })
                    : t('skillsMcp.deleteMcpConfirmTitle', { name: pendingDelete.name })}
                </AlertDialogTitle>
                <AlertDialogDescription asChild>
                  <div className="space-y-2.5 text-sm text-muted-foreground">
                    <p>
                      {pendingDelete.kind === 'skill'
                        ? t('skillsMcp.deleteSkillConfirmDesc', { name: pendingDelete.name })
                        : t('skillsMcp.deleteMcpConfirmDesc', { name: pendingDelete.name })}
                    </p>
                    {pendingDelete.kind === 'skill' && pendingDelete.managedOwner && (
                      <div className="rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-foreground">
                        {t('skillsMcp.managedByPrefix')}
                        <span className="font-mono font-medium">{pendingDelete.managedOwner}</span>
                        {t('skillsMcp.managedBySuffix')}
                      </div>
                    )}
                  </div>
                </AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel disabled={deleting}>{t('skillsMcp.cancel')}</AlertDialogCancel>
                <LoadingButton
                  type="button"
                  variant="destructive"
                  pending={deleting}
                  onClick={handleConfirmDelete}
                >
                  {pendingDelete.kind === 'skill' ? t('skillsMcp.deleteSkillBtn') : t('skillsMcp.deleteServer')}
                </LoadingButton>
              </AlertDialogFooter>
            </>
          )}
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
