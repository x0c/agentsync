import {
  Badge,
  Button,
  FilterBar,
  FilterSelect,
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
import { ChevronRight, FileCode2, Info, Pencil } from 'lucide-react'
import { useMemo, useState } from 'react'
import { api, applyPolicyToggle, formatBytes, formatRuntimeName } from '../api/client'
import type { InspectResponse, MCPServerInspect, SkillInspect, SyncPolicy } from '../api/types'

interface SkillsMcpViewProps {
  data: InspectResponse | null
  subTab: 'skills' | 'mcp'
  onSubTabChange: (tab: 'skills' | 'mcp') => void
  onPolicyUpdated: (policy: SyncPolicy) => void
  onOpenDoc: (relPath: string) => void
}

function isDenied(deniedList: string[] | undefined, runtimeName: string): boolean {
  if (!deniedList || deniedList.length === 0) return false
  return deniedList.some((r) => r.toLowerCase() === runtimeName.toLowerCase())
}

export function SkillsMcpView({
  data,
  subTab,
  onSubTabChange,
  onPolicyUpdated,
  onOpenDoc,
}: SkillsMcpViewProps) {
  const [query, setQuery] = useState('')
  const [runtimeFilter, setRuntimeFilter] = useState('__all__')
  const [selectedSkill, setSelectedSkill] = useState<SkillInspect | null>(null)
  const [selectedMcp, setSelectedMcp] = useState<MCPServerInspect | null>(null)
  const [pendingKeys, setPendingKeys] = useState<Set<string>>(new Set())

  const installedRuntimes = useMemo(
    () => (data?.runtimes ?? []).filter((rt) => rt.installed),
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
      const actionVerb = nextEnabled ? 'Enabled' : 'Disabled'
      const rtLabel = formatRuntimeName(runtimeName)
      toast(`${actionVerb} ${itemName} for ${rtLabel}`, {
        duration: 5000,
        action: {
          label: 'Undo',
          onClick: () => {
            const reverted = applyPolicyToggle(nextPolicy, kind, itemName, runtimeName, !nextEnabled)
            api
              .savePolicy(reverted)
              .then(() => {
                onPolicyUpdated(reverted)
              })
              .catch((err) => {
                toast.error(err instanceof Error ? err.message : 'Undo failed')
              })
          },
        },
      })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to update policy')
    } finally {
      setPendingKeys((prev) => {
        const copy = new Set(prev)
        copy.delete(key)
        return copy
      })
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
      return <span className="text-muted-foreground">All tools ({totalTools})</span>
    }
    const hiddenPreview = deniedInstalled
      .slice(0, 2)
      .map((r) => formatRuntimeName(r.name))
      .join(', ')
    const extra = deniedInstalled.length > 2 ? ` +${deniedInstalled.length - 2}` : ''
    return (
      <div className="flex items-center justify-end gap-2">
        <span className="hidden text-[11px] text-muted-foreground sm:inline">
          Off for {hiddenPreview}
          {extra}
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
            <TabsTrigger value="skills">Skills ({data.skills.length})</TabsTrigger>
            <TabsTrigger value="mcp">MCP Servers ({data.mcpServers.length})</TabsTrigger>
          </TabsList>
        </Tabs>

        <FilterBar
          className="flex-1 justify-end"
          searchValue={query}
          onSearchChange={setQuery}
          searchPlaceholder={subTab === 'skills' ? 'Filter skills...' : 'Filter MCP servers...'}
          searchInputClassName="w-56"
          right={
            <FilterSelect
              value={runtimeFilter}
              onValueChange={setRuntimeFilter}
              options={[
                { value: '__all__', label: 'All tools' },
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
            ? 'Startup index tokens measure only the frontmatter description loaded into agent context, not the full SKILL.md body. Click a skill to manage per-tool availability, or pick a single tool above for inline toggles.'
            : `Each enabled MCP server adds roughly ~${mcpPerServer} startup index tokens for tool schema definitions. Secret env and header values are never displayed.`}
        </span>
      </p>

      {/* Clean, calm list — single inline switch when filtered to 1 tool, concise summary otherwise */}
      <Panel flush className="mb-0 overflow-hidden">
        <div className="overflow-x-auto">
          {subTab === 'skills' ? (
            <table className="w-full border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-border bg-muted/40 text-muted-foreground">
                  <th className="py-2.5 pl-5 pr-3 font-medium">Skill</th>
                  <th className="px-3 py-2.5 font-medium whitespace-nowrap" title="Startup frontmatter description tokens">
                    Startup index
                  </th>
                  <th className="py-2.5 pl-3 pr-5 text-right font-medium whitespace-nowrap">
                    {singleRuntime ? formatRuntimeName(singleRuntime.name) : 'Availability'}
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {filteredSkills.length === 0 ? (
                  <tr>
                    <td colSpan={3} className="px-5 py-8 text-center text-muted-foreground">
                      No matching skills found.
                    </td>
                  </tr>
                ) : (
                  filteredSkills.map((sk) => (
                    <tr
                      key={sk.name}
                      onClick={() => setSelectedSkill(sk)}
                      className="cursor-pointer transition-colors hover:bg-accent/40"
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
                        {sk.descriptionTokens} tokens
                      </td>
                      <td
                        className="py-3 pl-3 pr-5 text-right whitespace-nowrap"
                        onClick={singleRuntime ? (e) => e.stopPropagation() : undefined}
                      >
                        {singleRuntime ? (
                          <div className="inline-flex items-center justify-end">
                            <Switch
                              checked={!isDenied(sk.deniedRuntimes, singleRuntime.name)}
                              disabled={pendingKeys.has(`skills:${sk.name}:${singleRuntime.name}`)}
                              aria-label={`Toggle ${sk.name} for ${formatRuntimeName(singleRuntime.name)}`}
                              onCheckedChange={(checked) =>
                                handleToggle('skills', sk.name, singleRuntime.name, checked)
                              }
                            />
                          </div>
                        ) : (
                          <div className="inline-flex items-center justify-end gap-2">
                            {renderAvailability(sk.deniedRuntimes)}
                            <ChevronRight className="h-3.5 w-3.5 text-muted-foreground/60" />
                          </div>
                        )}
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
                  <th className="py-2.5 pl-5 pr-3 font-medium">MCP Server</th>
                  <th className="px-3 py-2.5 font-medium whitespace-nowrap">Transport</th>
                  <th className="px-3 py-2.5 font-medium whitespace-nowrap" title="Estimated startup tool schema tokens">
                    Startup index
                  </th>
                  <th className="py-2.5 pl-3 pr-5 text-right font-medium whitespace-nowrap">
                    {singleRuntime ? formatRuntimeName(singleRuntime.name) : 'Availability'}
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {filteredMcp.length === 0 ? (
                  <tr>
                    <td colSpan={4} className="px-5 py-8 text-center text-muted-foreground">
                      No matching MCP servers found.
                    </td>
                  </tr>
                ) : (
                  filteredMcp.map((srv) => (
                    <tr
                      key={srv.name}
                      onClick={() => setSelectedMcp(srv)}
                      className="cursor-pointer transition-colors hover:bg-accent/40"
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
                        ~{mcpPerServer} tokens
                      </td>
                      <td
                        className="py-3 pl-3 pr-5 text-right whitespace-nowrap"
                        onClick={singleRuntime ? (e) => e.stopPropagation() : undefined}
                      >
                        {singleRuntime ? (
                          <div className="inline-flex items-center justify-end">
                            <Switch
                              checked={!isDenied(srv.deniedRuntimes, singleRuntime.name)}
                              disabled={pendingKeys.has(`mcp:${srv.name}:${singleRuntime.name}`)}
                              aria-label={`Toggle ${srv.name} for ${formatRuntimeName(singleRuntime.name)}`}
                              onCheckedChange={(checked) =>
                                handleToggle('mcp', srv.name, singleRuntime.name, checked)
                              }
                            />
                          </div>
                        ) : (
                          <div className="inline-flex items-center justify-end gap-2">
                            {renderAvailability(srv.deniedRuntimes)}
                            <ChevronRight className="h-3.5 w-3.5 text-muted-foreground/60" />
                          </div>
                        )}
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
                  {activeSkillDetail.description || 'No description in frontmatter.'}
                </SheetDescription>
              </SheetHeader>

              <div className="flex flex-1 flex-col gap-5 px-6 py-5">
              <div className="grid grid-cols-2 gap-3 rounded-lg border border-border bg-muted/30 p-3 text-xs">
                <div>
                  <div className="text-muted-foreground">Startup index</div>
                  <div className="mt-0.5 font-mono font-semibold">{activeSkillDetail.descriptionTokens} tokens</div>
                </div>
                <div>
                  <div className="text-muted-foreground">Full SKILL.md size</div>
                  <div className="mt-0.5 font-mono font-semibold">{formatBytes(activeSkillDetail.totalBytes)}</div>
                </div>
              </div>

              <div className="space-y-2">
                <div className="text-xs font-medium text-muted-foreground">Files</div>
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
                <div className="text-xs font-medium text-muted-foreground">Enabled per tool</div>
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
              <div className="mt-auto border-t border-border px-6 py-4">
                <Button
                  className="w-full gap-1.5"
                  onClick={() => {
                    const target = `skills/${activeSkillDetail.name}/SKILL.md`
                    setSelectedSkill(null)
                    onOpenDoc(target)
                  }}
                >
                  <Pencil className="h-3.5 w-3.5" />
                  Open SKILL.md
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
                  {activeMcpDetail.transport || 'stdio'} · ~{mcpPerServer} estimated startup index tokens
                </SheetDescription>
              </SheetHeader>

              <div className="flex flex-1 flex-col gap-5 px-6 py-5">
              <div className="space-y-3 text-xs">
                {activeMcpDetail.url && (
                  <div>
                    <div className="text-muted-foreground">Endpoint (redacted)</div>
                    <div className="mt-1 break-all rounded-md border border-border bg-muted/40 p-2 font-mono">
                      {activeMcpDetail.url}
                    </div>
                  </div>
                )}
                {activeMcpDetail.command && (
                  <div>
                    <div className="text-muted-foreground">Command</div>
                    <div className="mt-1 break-all rounded-md border border-border bg-muted/40 p-2 font-mono">
                      {[activeMcpDetail.command, ...(activeMcpDetail.args ?? [])].join(' ')}
                    </div>
                  </div>
                )}
                {activeMcpDetail.envKeys && activeMcpDetail.envKeys.length > 0 && (
                  <div>
                    <div className="text-muted-foreground">Environment keys (values redacted)</div>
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
                    <div className="text-muted-foreground">Header keys (values redacted)</div>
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
                <div className="text-xs font-medium text-muted-foreground">Enabled per tool</div>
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
            </>
          )}
        </SheetContent>
      </Sheet>
    </div>
  )
}
