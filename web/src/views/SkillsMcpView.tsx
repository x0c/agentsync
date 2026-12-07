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
import { ChevronRight, FileCode2, Info, Pencil, Trash2 } from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { api, applyPolicyToggle, formatBytes, formatRuntimeName } from '../api/client'
import type { InspectResponse, MCPServerInspect, SkillInspect, SyncPolicy } from '../api/types'
import { useI18n } from '../i18n'

interface SkillsMcpViewProps {
  data: InspectResponse | null
  subTab: 'skills' | 'mcp'
  onSubTabChange: (sub: 'skills' | 'mcp') => void
  onPolicyUpdated: (policy: SyncPolicy) => void
  onRefresh: () => void
  onOpenDoc: (relPath: string) => void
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

  const installedRuntimes = useMemo(
    () => (data?.runtimes ?? []).filter((r) => r.installed),
    [data?.runtimes],
  )

  const singleRuntime = useMemo(() => {
    if (runtimeFilter === '__all__') return null
    return installedRuntimes.find((rt) => rt.name.toLowerCase() === runtimeFilter.toLowerCase()) ?? null
  }, [installedRuntimes, runtimeFilter])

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

    const nextPolicy = applyPolicyToggle(data.policy, kind, itemName, runtimeName, nextEnabled)
    setPendingKeys((prev) => new Set(prev).add(key))
    try {
      await api.savePolicy(nextPolicy)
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
              const reverted = applyPolicyToggle(nextPolicy, kind, itemName, runtimeName, !nextEnabled)
              api
                .savePolicy(reverted)
                .then(() => {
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
  const totalTools = installedRuntimes.length

  const activeSkillDetail = selectedSkill
    ? data.skills.find((s) => s.name === selectedSkill.name) ?? selectedSkill
    : null
  const activeMcpDetail = selectedMcp
    ? data.mcpServers.find((m) => m.name === selectedMcp.name) ?? selectedMcp
    : null

  const renderAvailability = (deniedRuntimes: string[] | undefined) => {
    const deniedInstalled = installedRuntimes.filter((rt) => isDenied(deniedRuntimes, rt.name))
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
          className="flex-1 justify-end"
          searchValue={query}
          onSearchChange={setQuery}
          searchPlaceholder={subTab === 'skills' ? t('skillsMcp.filterSkills') : t('skillsMcp.filterMcp')}
          searchInputClassName="w-56"
          right={
            <FilterSelect
              value={runtimeFilter}
              onValueChange={setRuntimeFilter}
              options={[
                { value: '__all__', label: t('skillsMcp.allTools') },
                ...installedRuntimes.map((rt) => ({ value: rt.name, label: formatRuntimeName(rt.name) })),
              ]}
              className="w-40"
            />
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
            <table className="w-full border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-border bg-muted/40 text-muted-foreground">
                  <th className="py-2.5 pl-5 pr-3 font-medium">{t('skillsMcp.col.skill')}</th>
                  <th className="px-3 py-2.5 font-medium whitespace-nowrap" title={t('skillsMcp.col.startupIndexSkillTitle')}>
                    {t('skillsMcp.col.startupIndex')}
                  </th>
                  <th className="py-2.5 pl-3 pr-5 text-right font-medium whitespace-nowrap">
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
                      <td className="max-w-[520px] py-3 pl-5 pr-3">
                        <div className="flex items-center gap-2">
                          <span className="truncate font-medium text-foreground">{sk.name}</span>
                          {sk.managedOwner && (
                            <Badge variant="outline" className="text-[10px] font-normal">
                              {sk.managedOwner}
                            </Badge>
                          )}
                        </div>
                        {sk.description && (
                          <div className="mt-0.5 truncate text-[11px] text-muted-foreground">{sk.description}</div>
                        )}
                      </td>
                      <td className="px-3 py-3 font-mono text-muted-foreground tabular-nums whitespace-nowrap">
                        {sk.descriptionTokens} {t('overview.tokens')}
                      </td>
                      <td
                        className="py-3 pl-3 pr-5 text-right whitespace-nowrap"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <div className="inline-flex items-center justify-end gap-2">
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
                              className="inline-flex items-center gap-2 text-right"
                            >
                              {renderAvailability(sk.deniedRuntimes)}
                              <ChevronRight className="h-3.5 w-3.5 text-muted-foreground/60" />
                            </button>
                          )}
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7 text-muted-foreground/70 opacity-75 transition-opacity hover:bg-destructive/10 hover:text-destructive focus-visible:opacity-100 md:opacity-0 md:group-hover:opacity-100 md:group-focus-within:opacity-100"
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
            <table className="w-full border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-border bg-muted/40 text-muted-foreground">
                  <th className="py-2.5 pl-5 pr-3 font-medium">{t('skillsMcp.col.mcpServer')}</th>
                  <th className="px-3 py-2.5 font-medium whitespace-nowrap">{t('skillsMcp.col.transport')}</th>
                  <th className="px-3 py-2.5 font-medium whitespace-nowrap" title={t('skillsMcp.col.startupIndexMcpTitle')}>
                    {t('skillsMcp.col.startupIndex')}
                  </th>
                  <th className="py-2.5 pl-3 pr-5 text-right font-medium whitespace-nowrap">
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
                      <td className="max-w-[420px] py-3 pl-5 pr-3">
                        <div className="truncate font-medium text-foreground">{srv.name}</div>
                        <div className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">
                          {srv.url || [srv.command, ...(srv.args ?? [])].filter(Boolean).join(' ') || '—'}
                        </div>
                      </td>
                      <td className="px-3 py-3 font-mono text-muted-foreground whitespace-nowrap">
                        {srv.transport || 'stdio'}
                      </td>
                      <td className="px-3 py-3 font-mono text-muted-foreground tabular-nums whitespace-nowrap">
                        ~{mcpPerServer} {t('overview.tokens')}
                      </td>
                      <td
                        className="py-3 pl-3 pr-5 text-right whitespace-nowrap"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <div className="inline-flex items-center justify-end gap-2">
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
                              className="inline-flex items-center gap-2 text-right"
                            >
                              {renderAvailability(srv.deniedRuntimes)}
                              <ChevronRight className="h-3.5 w-3.5 text-muted-foreground/60" />
                            </button>
                          )}
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7 text-muted-foreground/70 opacity-75 transition-opacity hover:bg-destructive/10 hover:text-destructive focus-visible:opacity-100 md:opacity-0 md:group-hover:opacity-100 md:group-focus-within:opacity-100"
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
        <SheetContent className="flex flex-col gap-0 overflow-y-auto p-0 sm:max-w-md">
          {activeSkillDetail && (
            <>
              <SheetHeader className="border-b border-border px-6 py-5">
                <SheetTitle>{activeSkillDetail.name}</SheetTitle>
                <SheetDescription className="leading-relaxed">
                  {activeSkillDetail.description || t('skillsMcp.noDescription')}
                </SheetDescription>
              </SheetHeader>

              <div className="flex flex-1 flex-col gap-5 px-6 py-5">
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

                <div className="space-y-2">
                  <div className="text-xs font-medium text-muted-foreground">{t('skillsMcp.enabledPerTool')}</div>
                  <div className="divide-y divide-border rounded-lg border border-border">
                    {installedRuntimes.map((rt) => {
                      const enabled = !isDenied(activeSkillDetail.deniedRuntimes, rt.name)
                      const key = `skills:${activeSkillDetail.name}:${rt.name}`
                      return (
                        <div key={rt.name} className="flex items-center justify-between px-3 py-2 text-xs">
                          <span>{formatRuntimeName(rt.name)}</span>
                          <Switch
                            checked={enabled}
                            disabled={pendingKeys.has(key)}
                            onCheckedChange={(checked) => handleToggle('skills', activeSkillDetail.name, rt.name, checked)}
                          />
                        </div>
                      )
                    })}
                  </div>
                </div>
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
        <SheetContent className="flex flex-col gap-0 overflow-y-auto p-0 sm:max-w-md">
          {activeMcpDetail && (
            <>
              <SheetHeader className="border-b border-border px-6 py-5">
                <SheetTitle>{activeMcpDetail.name}</SheetTitle>
                <SheetDescription>
                  {t('skillsMcp.mcpSheetDesc', {
                    transport: activeMcpDetail.transport || 'stdio',
                    tokens: mcpPerServer,
                  })}
                </SheetDescription>
              </SheetHeader>

              <div className="flex flex-1 flex-col gap-5 px-6 py-5">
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

                <div className="space-y-2">
                  <div className="text-xs font-medium text-muted-foreground">{t('skillsMcp.enabledPerTool')}</div>
                  <div className="divide-y divide-border rounded-lg border border-border">
                    {installedRuntimes.map((rt) => {
                      const enabled = !isDenied(activeMcpDetail.deniedRuntimes, rt.name)
                      const key = `mcp:${activeMcpDetail.name}:${rt.name}`
                      return (
                        <div key={rt.name} className="flex items-center justify-between px-3 py-2 text-xs">
                          <span>{formatRuntimeName(rt.name)}</span>
                          <Switch
                            checked={enabled}
                            disabled={pendingKeys.has(key)}
                            onCheckedChange={(checked) => handleToggle('mcp', activeMcpDetail.name, rt.name, checked)}
                          />
                        </div>
                      )
                    })}
                  </div>
                </div>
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
