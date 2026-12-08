import {
  AppFrame,
  AppTopbar,
  Button,
  type CommandAction,
  CommandPalette,
  LoadingButton,
  LocaleSwitcher,
  MobileTabBar,
  Notice,
  SideNav,
  SideNavItem,
  SideNavSection,
  StatusDot,
  Toaster,
  toast,
} from '@x0c/ui'
import { FileText, History, Home, Languages, Layers, Loader2, Moon, Radio, Search, Sun } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, formatRuntimeName } from './api/client'
import type { InspectResponse, SyncPolicy } from './api/types'
import { AgentSyncMark } from './components/BrandMark'
import { LOCALE_OPTIONS, type Locale, formatWatchDetail, useI18n } from './i18n'
import { DocsView } from './views/DocsView'
import { OverviewView } from './views/OverviewView'
import { SkillsMcpView } from './views/SkillsMcpView'
import { SyncHistoryView } from './views/SyncHistoryView'

type Tab = 'overview' | 'docs' | 'skills-mcp' | 'sync'

function getInitialTheme(): 'light' | 'dark' {
  try {
    const saved = localStorage.getItem('agentsync-theme')
    if (saved === 'light' || saved === 'dark') return saved
  } catch {
    // ignore
  }
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export function App() {
  const { locale, setLocale, t } = useI18n()
  const [tab, setTab] = useState<Tab>('overview')
  const [theme, setTheme] = useState<'light' | 'dark'>(getInitialTheme)
  const [cmdOpen, setCmdOpen] = useState(false)
  const [selectedRuntime, setSelectedRuntime] = useState<string>('')
  const [repoPath, setRepoPath] = useState<string>('')
  const [activeDocPath, setActiveDocPath] = useState<string>('AGENTS.md')
  const [skillsSubTab, setSkillsSubTab] = useState<'skills' | 'mcp'>('skills')
  const [initialMcpName, setInitialMcpName] = useState<string | null>(null)
  const [data, setData] = useState<InspectResponse | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [syncing, setSyncing] = useState(false)
  const [probingMcp, setProbingMcp] = useState(false)
  const probingMcpRef = useRef(false)
  const autoProbedRef = useRef(false)
  const [watchPendingAction, setWatchPendingAction] = useState<'enable' | 'disable' | null>(null)
  const watchBusyRef = useRef(false)
  const docsDirtyRef = useRef(false)
  const fetchGen = useRef(0)

  const navigateTab = useCallback(
    (next: Tab) => {
      if (tab === 'docs' && next !== 'docs' && docsDirtyRef.current) {
        if (!window.confirm(t('docs.discardConfirm'))) return
        docsDirtyRef.current = false
      }
      setTab(next)
    },
    [tab, t],
  )

  const watchBusy = watchPendingAction !== null
  const watchRunning = Boolean(data?.watch.running)
  const watchUnsupported = (data?.watch.detail || '').toLowerCase() === 'unsupported platform'

  useEffect(() => {
    const root = document.documentElement
    root.dataset.theme = theme
    root.classList.toggle('dark', theme === 'dark')
    try {
      localStorage.setItem('agentsync-theme', theme)
    } catch {
      // ignore
    }
  }, [theme])

  const loadInspect = useCallback(
    async (rtName?: string, repo?: string) => {
      const gen = ++fetchGen.current
      try {
        const res = await api.inspect(rtName || undefined, repo || undefined)
        if (gen !== fetchGen.current) return
        setLoadError(null)
        if (!rtName && !res.effectiveContext) {
          const firstInstalled = res.runtimes.find((r) => r.installed)?.name ?? res.runtimes[0]?.name
          if (firstInstalled) {
            setSelectedRuntime(firstInstalled)
            const withEff = await api.inspect(firstInstalled, repo || undefined)
            if (gen !== fetchGen.current) return
            setData(withEff)
            return
          }
        }
        setData(res)
      } catch (err) {
        if (gen !== fetchGen.current) return
        setLoadError(err instanceof Error ? err.message : t('error.inspectFailed'))
      }
    },
    [t],
  )

  useEffect(() => {
    void loadInspect(selectedRuntime, repoPath)
  }, [loadInspect, selectedRuntime, repoPath])

  // Live SSE updates when files change externally, and auto-reload if server version changes
  const serverVersionRef = useRef<string | null>(null)
  useEffect(() => {
    const es = new EventSource('/api/events')
    es.addEventListener('ready', (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data) as { version?: string }
        if (parsed.version) {
          if (serverVersionRef.current && serverVersionRef.current !== parsed.version) {
            window.location.reload()
            return
          }
          serverVersionRef.current = parsed.version
        }
      } catch {
        // ignore legacy ready payloads
      }
    })
    es.addEventListener('changed', () => {
      void loadInspect(selectedRuntime, repoPath)
    })
    return () => {
      es.close()
    }
  }, [loadInspect, selectedRuntime, repoPath])

  // Global Cmd+K shortcut
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setCmdOpen((open) => !open)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const handleQuickSync = async () => {
    if (syncing) return
    setSyncing(true)
    try {
      await api.syncApply(false)
      toast.success(t('toast.synced'))
      void loadInspect(selectedRuntime, repoPath)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('toast.syncFailed'))
    } finally {
      setSyncing(false)
    }
  }

  const handleToggleWatch = useCallback(
    async (enable: boolean) => {
      if (watchBusyRef.current || !data || watchUnsupported) return
      const action = enable ? 'enable' : 'disable'
      watchBusyRef.current = true
      setWatchPendingAction(action)
      try {
        const nextWatch = await api.setWatch(action)
        setData((prev) => (prev ? { ...prev, watch: nextWatch } : prev))
        toast.success(enable ? t('watch.enabledToast') : t('watch.disabledToast'))
        void loadInspect(selectedRuntime, repoPath)
      } catch (err) {
        toast.error(err instanceof Error ? err.message : t('watch.updateFailed'))
      } finally {
        watchBusyRef.current = false
        setWatchPendingAction(null)
      }
    },
    [data, loadInspect, repoPath, selectedRuntime, t, watchUnsupported],
  )

  const handlePolicyUpdated = useCallback(
    (nextPolicy: SyncPolicy) => {
      setData((prev) => (prev ? { ...prev, policy: nextPolicy } : prev))
      void loadInspect(selectedRuntime, repoPath)
    },
    [loadInspect, selectedRuntime, repoPath],
  )

  const openDoc = useCallback(
    (relPath: string) => {
      if (tab === 'docs' && relPath !== activeDocPath && docsDirtyRef.current) {
        if (!window.confirm(t('docs.discardConfirm'))) return
        docsDirtyRef.current = false
      }
      setActiveDocPath(relPath)
      setTab('docs')
    },
    [activeDocPath, tab, t],
  )

  const openSkillsMcp = useCallback(
    (sub: 'skills' | 'mcp') => {
      if (tab === 'docs' && docsDirtyRef.current) {
        if (!window.confirm(t('docs.discardConfirm'))) return
        docsDirtyRef.current = false
      }
      setSkillsSubTab(sub)
      setTab('skills-mcp')
    },
    [tab, t],
  )

  const openMcpServer = useCallback(
    (name: string) => {
      if (tab === 'docs' && docsDirtyRef.current) {
        if (!window.confirm(t('docs.discardConfirm'))) return
        docsDirtyRef.current = false
      }
      setInitialMcpName(name)
      setSkillsSubTab('mcp')
      setTab('skills-mcp')
    },
    [tab, t],
  )

  const handleProbeMcp = useCallback(
    async (name?: string, silent = false) => {
      if (probingMcpRef.current) return
      probingMcpRef.current = true
      setProbingMcp(true)
      try {
        const res = await api.probeMcp(name)
        await loadInspect(selectedRuntime, repoPath)
        if (!silent) {
          if (name && res.servers.length === 1) {
            const s = res.servers[0]
            if (s.tokensSource === 'measured') {
              toast.success(
                t('skillsMcp.probeSingleDoneToast', {
                  name: s.name,
                  count: s.toolCount ?? 0,
                  tokens: (s.schemaTokens ?? 0).toLocaleString(),
                }),
              )
            } else {
              toast.error(s.probeError || t('skillsMcp.probeFailedToast'))
            }
          } else {
            const measured = res.servers.filter((s) => s.tokensSource === 'measured').length
            toast.success(t('skillsMcp.probeDoneToast', { measured, total: res.servers.length }))
          }
        }
      } catch (err) {
        if (!silent) {
          toast.error(err instanceof Error ? err.message : t('skillsMcp.probeFailedToast'))
        }
      } finally {
        probingMcpRef.current = false
        setProbingMcp(false)
      }
    },
    [loadInspect, repoPath, selectedRuntime, t],
  )

  // Non-blocking background auto-probe on first load if any MCP server has never been probed yet.
  useEffect(() => {
    if (autoProbedRef.current || !data || data.mcpServers.length === 0) return
    const hasUnprobed = data.mcpServers.some((s) => !s.tokensSource || s.tokensSource === 'estimated')
    if (!hasUnprobed) {
      autoProbedRef.current = true
      return
    }
    autoProbedRef.current = true
    void handleProbeMcp(undefined, true)
  }, [data, handleProbeMcp])

  const navItems = useMemo(
    () => [
      { id: 'overview' as const, label: t('nav.overview'), icon: Home },
      { id: 'docs' as const, label: t('nav.docs'), icon: FileText },
      { id: 'skills-mcp' as const, label: t('nav.skillsMcp'), icon: Layers },
      { id: 'sync' as const, label: t('nav.sync'), icon: History },
    ],
    [t],
  )

  const commandActions: CommandAction[] = useMemo(() => {
    const actions: CommandAction[] = [
      ...navItems.map((item) => ({
        id: `nav:${item.id}`,
        label: item.label,
        group: t('cmd.group.navigation'),
        icon: item.icon,
        onSelect: () => navigateTab(item.id),
      })),
      ...(data?.runtimes
        .filter((r) => r.installed)
        .map((r) => ({
          id: `rt:${r.name}`,
          label: t('cmd.inspectRuntime', { runtime: formatRuntimeName(r.name) }),
          group: t('cmd.group.runtimes'),
          icon: Home,
          onSelect: () => {
            setSelectedRuntime(r.name)
            navigateTab('overview')
          },
        })) ?? []),
      ...(data?.skills.slice(0, 30).map((sk) => ({
        id: `skill:${sk.name}`,
        label: t('cmd.openSkill', { name: sk.name }),
        group: t('cmd.group.skills'),
        icon: FileText,
        onSelect: () => openDoc(`skills/${sk.name}/SKILL.md`),
      })) ?? []),
      {
        id: 'pref:watch',
        label: watchRunning ? t('cmd.disableWatch') : t('cmd.enableWatch'),
        group: t('cmd.group.preferences'),
        icon: Radio,
        onSelect: () => void handleToggleWatch(!watchRunning),
      },
      {
        id: 'pref:locale',
        label: locale === 'zh' ? t('cmd.switchLanguageToEn') : t('cmd.switchLanguageToZh'),
        group: t('cmd.group.preferences'),
        icon: Languages,
        onSelect: () => setLocale(locale === 'zh' ? 'en' : 'zh'),
      },
      {
        id: 'pref:theme',
        label: theme === 'dark' ? t('topbar.switchToLight') : t('topbar.switchToDark'),
        group: t('cmd.group.preferences'),
        icon: theme === 'dark' ? Sun : Moon,
        onSelect: () => setTheme((cur) => (cur === 'dark' ? 'light' : 'dark')),
      },
    ]
    return actions
  }, [data?.runtimes, data?.skills, handleToggleWatch, locale, navItems, navigateTab, openDoc, setLocale, t, theme, watchRunning])

  const watchSubLabel = watchBusy
    ? watchPendingAction === 'enable'
      ? t('watch.starting')
      : t('watch.stopping')
    : watchUnsupported
      ? t('watch.unsupported')
      : watchRunning
        ? t('watch.activeDesc')
        : t('watch.offDesc')

  const watchTooltip = [formatWatchDetail(data?.watch, t), data?.watch.servicePath].filter(Boolean).join('\n')

  const brand = (
    <span className="inline-flex items-center gap-2 font-semibold tracking-tight">
      <AgentSyncMark className="h-6 w-6" />
      <span>AgentSync</span>
    </span>
  )

  return (
    <div className="min-h-svh bg-background text-foreground">
      <AppTopbar product="" brand={brand} onBrandClick={() => navigateTab('overview')}>
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setCmdOpen(true)}
            className="inline-flex h-8 w-8 items-center justify-center p-0 text-xs text-muted-foreground sm:w-auto sm:gap-2 sm:px-2.5"
            aria-label={t('topbar.openCommandPalette')}
          >
            <Search className="size-3.5" />
            <span className="hidden sm:inline">{t('topbar.search')}</span>
            <kbd className="hidden rounded border border-border bg-muted px-1 py-0.5 font-mono text-[10px] leading-none sm:inline">
              ⌘K
            </kbd>
          </Button>
          <LocaleSwitcher
            value={locale}
            options={LOCALE_OPTIONS}
            onChange={(next) => setLocale(next as Locale)}
            ariaLabel={t('topbar.switchLanguage')}
            compactOnMobile
          />
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="h-8 w-8"
            aria-label={theme === 'dark' ? t('topbar.switchToLight') : t('topbar.switchToDark')}
            onClick={() => setTheme((cur) => (cur === 'dark' ? 'light' : 'dark'))}
          >
            {theme === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}
          </Button>
          <LoadingButton size="sm" className="h-8 px-3 text-xs" pending={syncing} onClick={handleQuickSync}>
            {t('topbar.syncNow')}
          </LoadingButton>
        </div>
      </AppTopbar>

      <MobileTabBar
        items={navItems.map((item) => ({
          id: item.id,
          label: item.label,
          icon: item.icon,
        }))}
        activeId={tab}
        label={t('nav.navigationAria')}
        onSelect={(id) => navigateTab(id as Tab)}
      />

      <AppFrame
        sidebar={
          <SideNav label={t('nav.navigationAria')}>
            <SideNavSection>
              {navItems.map((item) => (
                <SideNavItem
                  key={item.id}
                  active={tab === item.id}
                  icon={item.icon}
                  onClick={() => navigateTab(item.id)}
                >
                  {item.label}
                </SideNavItem>
              ))}
            </SideNavSection>
            <div className="mt-6 border-t border-border px-2 pt-3">
              <button
                type="button"
                role="switch"
                aria-checked={watchRunning}
                aria-busy={watchBusy}
                aria-label={t('watch.toggleAria')}
                disabled={watchBusy || !data || watchUnsupported}
                title={watchTooltip}
                onClick={() => void handleToggleWatch(!watchRunning)}
                className="group w-full rounded-lg border border-border bg-card/60 px-2.5 py-2 text-left transition-colors hover:border-foreground/25 hover:bg-accent/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-60"
              >
                <div className="flex items-center justify-between gap-2">
                  <StatusDot
                    tone={watchBusy ? 'warning' : watchRunning ? 'success' : 'neutral'}
                    className="text-xs font-medium text-foreground"
                  >
                    {t('watch.title')}
                  </StatusDot>
                  {watchBusy ? (
                    <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-muted-foreground" />
                  ) : (
                    <span
                      aria-hidden="true"
                      className={`inline-flex h-4 w-7 shrink-0 items-center rounded-full p-0.5 transition-colors ${
                        watchRunning ? 'bg-foreground' : 'bg-muted-foreground/30'
                      }`}
                    >
                      <span
                        className={`h-3 w-3 rounded-full bg-background shadow-xs transition-transform ${
                          watchRunning ? 'translate-x-3' : 'translate-x-0'
                        }`}
                      />
                    </span>
                  )}
                </div>
                <div className="mt-1 truncate pl-3.5 text-[11px] text-muted-foreground">
                  {watchSubLabel}
                </div>
              </button>
              <div className="mt-2 truncate px-1 font-mono text-[11px] text-muted-foreground/80">
                {data?.displayConfigRoot || '~/.config/agentsync'}
              </div>
            </div>
          </SideNav>
        }
      >
        <div className="pb-8">
          {loadError && (
            <div className="mb-4">
              <Notice tone="error">{loadError}</Notice>
            </div>
          )}

          {tab === 'overview' && (
            <OverviewView
              data={data}
              selectedRuntime={selectedRuntime}
              onSelectRuntime={setSelectedRuntime}
              repoPath={repoPath}
              onChangeRepoPath={setRepoPath}
              onOpenDoc={openDoc}
              onOpenSkillsMcp={openSkillsMcp}
              onOpenMcpServer={openMcpServer}
              probingMcp={probingMcp}
              onProbeMcp={() => void handleProbeMcp()}
            />
          )}

          {tab === 'docs' && (
            <DocsView
              activePath={activeDocPath}
              onSelectPath={setActiveDocPath}
              isDark={theme === 'dark'}
              onSaved={() => void loadInspect(selectedRuntime, repoPath)}
              onDirtyChange={(dirty) => {
                docsDirtyRef.current = dirty
              }}
            />
          )}

          {tab === 'skills-mcp' && (
            <SkillsMcpView
              data={data}
              subTab={skillsSubTab}
              onSubTabChange={setSkillsSubTab}
              onPolicyUpdated={handlePolicyUpdated}
              onRefresh={() => void loadInspect(selectedRuntime, repoPath)}
              onOpenDoc={openDoc}
              probingMcp={probingMcp}
              onProbeMcp={(name) => void handleProbeMcp(name)}
              initialMcpName={initialMcpName}
              onClearInitialMcp={() => setInitialMcpName(null)}
            />
          )}

          {tab === 'sync' && (
            <SyncHistoryView
              data={data}
              watchBusy={watchBusy}
              onToggleWatch={handleToggleWatch}
              onRefresh={() => void loadInspect(selectedRuntime, repoPath)}
            />
          )}
        </div>
      </AppFrame>

      <CommandPalette
        open={cmdOpen}
        onOpenChange={setCmdOpen}
        items={commandActions}
        placeholder={t('cmd.placeholder')}
        emptyLabel={t('cmd.empty')}
        title={t('cmd.title')}
        disableShortcut
      />
      <Toaster />
    </div>
  )
}

export default App
