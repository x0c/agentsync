import {
  AppFrame,
  AppTopbar,
  Button,
  type CommandAction,
  CommandPalette,
  LoadingButton,
  MobileTabBar,
  Notice,
  SideNav,
  SideNavItem,
  SideNavSection,
  StatusDot,
  Toaster,
  toast,
} from '@x0c/ui'
import { FileText, History, Home, Layers, Moon, Search, Sun } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, formatRuntimeName } from './api/client'
import type { InspectResponse, SyncPolicy } from './api/types'
import { AgentSyncMark } from './components/BrandMark'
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
  const [tab, setTab] = useState<Tab>('overview')
  const [theme, setTheme] = useState<'light' | 'dark'>(getInitialTheme)
  const [cmdOpen, setCmdOpen] = useState(false)
  const [selectedRuntime, setSelectedRuntime] = useState<string>('')
  const [repoPath, setRepoPath] = useState<string>('')
  const [activeDocPath, setActiveDocPath] = useState<string>('AGENTS.md')
  const [skillsSubTab, setSkillsSubTab] = useState<'skills' | 'mcp'>('skills')
  const [data, setData] = useState<InspectResponse | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [syncing, setSyncing] = useState(false)
  const fetchGen = useRef(0)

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
        setLoadError(err instanceof Error ? err.message : 'Failed to inspect AgentSync state')
      }
    },
    [],
  )

  useEffect(() => {
    void loadInspect(selectedRuntime, repoPath)
  }, [loadInspect, selectedRuntime, repoPath])

  // Live SSE updates when files change externally
  useEffect(() => {
    const es = new EventSource('/api/events')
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
      toast.success('Synced to installed tools')
      void loadInspect(selectedRuntime, repoPath)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Sync failed')
    } finally {
      setSyncing(false)
    }
  }

  const handlePolicyUpdated = useCallback(
    (nextPolicy: SyncPolicy) => {
      setData((prev) => (prev ? { ...prev, policy: nextPolicy } : prev))
      void loadInspect(selectedRuntime, repoPath)
    },
    [loadInspect, selectedRuntime, repoPath],
  )

  const openDoc = useCallback((relPath: string) => {
    setActiveDocPath(relPath)
    setTab('docs')
  }, [])

  const openSkillsMcp = useCallback((sub: 'skills' | 'mcp') => {
    setSkillsSubTab(sub)
    setTab('skills-mcp')
  }, [])

  const navItems = useMemo(
    () => [
      { id: 'overview' as const, label: 'Overview', icon: Home },
      { id: 'docs' as const, label: 'Docs', icon: FileText },
      { id: 'skills-mcp' as const, label: 'Skills & MCP', icon: Layers },
      { id: 'sync' as const, label: 'Sync & History', icon: History },
    ],
    [],
  )

  const commandActions: CommandAction[] = useMemo(() => {
    const actions: CommandAction[] = [
      ...navItems.map((item) => ({
        id: `nav:${item.id}`,
        label: item.label,
        group: 'Navigation',
        icon: item.icon,
        onSelect: () => setTab(item.id),
      })),
      ...(data?.runtimes
        .filter((r) => r.installed)
        .map((r) => ({
          id: `rt:${r.name}`,
          label: `Inspect ${formatRuntimeName(r.name)}`,
          group: 'Runtimes',
          icon: Home,
          onSelect: () => {
            setSelectedRuntime(r.name)
            setTab('overview')
          },
        })) ?? []),
      ...(data?.skills.slice(0, 30).map((sk) => ({
        id: `skill:${sk.name}`,
        label: `Open skill: ${sk.name}`,
        group: 'Skills',
        icon: FileText,
        onSelect: () => openDoc(`skills/${sk.name}/SKILL.md`),
      })) ?? []),
      {
        id: 'pref:theme',
        label: theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme',
        group: 'Preferences',
        icon: theme === 'dark' ? Sun : Moon,
        onSelect: () => setTheme((t) => (t === 'dark' ? 'light' : 'dark')),
      },
    ]
    return actions
  }, [data?.runtimes, data?.skills, navItems, openDoc, theme])

  const brand = (
    <span className="inline-flex items-center gap-2 font-semibold tracking-tight">
      <AgentSyncMark className="h-4.5 w-4.5" />
      <span>AgentSync</span>
    </span>
  )

  return (
    <div className="min-h-svh bg-background text-foreground">
      <AppTopbar product="" brand={brand} onBrandClick={() => setTab('overview')}>
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setCmdOpen(true)}
            className="hidden h-8 gap-2 px-2.5 text-xs text-muted-foreground sm:inline-flex"
            aria-label="Open command palette"
          >
            <Search className="size-3.5" />
            <span>Search...</span>
            <kbd className="rounded border border-border bg-muted px-1 py-0.5 font-mono text-[10px] leading-none">
              ⌘K
            </kbd>
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="h-8 w-8"
            aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
            onClick={() => setTheme((t) => (t === 'dark' ? 'light' : 'dark'))}
          >
            {theme === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}
          </Button>
          <LoadingButton size="sm" className="h-8 px-3 text-xs" pending={syncing} onClick={handleQuickSync}>
            Sync Now
          </LoadingButton>
        </div>
      </AppTopbar>

      <AppFrame
        sidebar={
          <SideNav>
            <SideNavSection>
              {navItems.map((item) => (
                <SideNavItem
                  key={item.id}
                  active={tab === item.id}
                  icon={item.icon}
                  onClick={() => setTab(item.id)}
                >
                  {item.label}
                </SideNavItem>
              ))}
            </SideNavSection>
            <div className="mt-6 border-t border-border px-2 pt-3 text-[11px] text-muted-foreground">
              <button
                type="button"
                onClick={() => setTab('sync')}
                className="flex items-center gap-1.5 text-left hover:text-foreground"
              >
                <StatusDot tone={data?.watch.running ? 'success' : 'neutral'}>
                  {data?.watch.running ? 'Watch active' : 'Watch off'}
                </StatusDot>
              </button>
              <div className="mt-1 truncate font-mono opacity-80">{data?.displayConfigRoot || '~/.config/agentsync'}</div>
            </div>
          </SideNav>
        }
      >
        <div className="pb-20 md:pb-8">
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
            />
          )}

          {tab === 'docs' && (
            <DocsView
              activePath={activeDocPath}
              onSelectPath={setActiveDocPath}
              isDark={theme === 'dark'}
              onSaved={() => void loadInspect(selectedRuntime, repoPath)}
            />
          )}

          {tab === 'skills-mcp' && (
            <SkillsMcpView
              data={data}
              subTab={skillsSubTab}
              onSubTabChange={setSkillsSubTab}
              onPolicyUpdated={handlePolicyUpdated}
              onOpenDoc={openDoc}
            />
          )}

          {tab === 'sync' && (
            <SyncHistoryView data={data} onRefresh={() => void loadInspect(selectedRuntime, repoPath)} />
          )}
        </div>
      </AppFrame>

      <MobileTabBar
        items={navItems.map((item) => ({
          id: item.id,
          label: item.label,
          icon: item.icon,
        }))}
        activeId={tab}
        onSelect={(id) => setTab(id as Tab)}
      />

      <CommandPalette open={cmdOpen} onOpenChange={setCmdOpen} items={commandActions} />
      <Toaster />
    </div>
  )
}

export default App
