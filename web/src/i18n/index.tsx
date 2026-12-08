import { ZH_LABEL, ZH_SYNC_DETAIL_RULES, zh } from './zh'
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'

export type Locale = 'zh' | 'en'

export const LOCALE_OPTIONS = [
  { value: 'zh', label: ZH_LABEL },
  { value: 'en', label: 'English' },
] as const

const STORAGE_KEY = 'agentsync-locale'

function getInitialLocale(): Locale {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved === 'zh' || saved === 'en') return saved
  } catch {
    // ignore storage errors
  }
  if (typeof navigator !== 'undefined') {
    const lang = (navigator.language || '').toLowerCase()
    if (lang.startsWith('zh')) return 'zh'
  }
  return 'en'
}

const en = {
  // Navigation & App Shell
  'nav.overview': 'Overview',
  'nav.docs': 'Docs',
  'nav.skillsMcp': 'Skills & MCP',
  'nav.sync': 'Sync & History',
  'nav.navigationAria': 'Navigation',
  'topbar.search': 'Search...',
  'topbar.openCommandPalette': 'Open command palette',
  'topbar.switchToLight': 'Switch to light theme',
  'topbar.switchToDark': 'Switch to dark theme',
  'topbar.switchLanguage': 'Switch language',
  'topbar.syncNow': 'Sync Now',

  // Command Palette
  'cmd.title': 'Command Palette',
  'cmd.placeholder': 'Jump to section or action...',
  'cmd.empty': 'No matching actions.',
  'cmd.group.navigation': 'Navigation',
  'cmd.group.runtimes': 'Agents',
  'cmd.group.skills': 'Skills',
  'cmd.group.preferences': 'Preferences',
  'cmd.inspectRuntime': 'Inspect {runtime}',
  'cmd.openSkill': 'Open skill: {name}',
  'cmd.switchLanguageToZh': `Switch language to ${ZH_LABEL}`,
  'cmd.switchLanguageToEn': 'Switch language to English',
  'cmd.enableWatch': 'Enable background auto-sync',
  'cmd.disableWatch': 'Disable background auto-sync',

  // Sidebar & Watch Control
  'watch.title': 'Auto-sync',
  'watch.activeDesc': 'Watching config changes',
  'watch.offDesc': 'Manual sync only',
  'watch.starting': 'Starting watcher...',
  'watch.stopping': 'Stopping watcher...',
  'watch.unsupported': 'Unsupported platform',
  'watch.toggleAria': 'Toggle background auto-sync',
  'watch.enabledToast': 'Background auto-sync enabled',
  'watch.disabledToast': 'Background auto-sync disabled',
  'watch.updateFailed': 'Failed to update background watch service',
  'watch.detail.running': 'Running — automatically syncs when config files change.',
  'watch.detail.disabled': 'Disabled — run Sync Now manually or turn on auto-sync.',
  'watch.detail.notInstalled': 'Not installed — turn on to automatically sync when files change.',
  'watch.detail.installedNotRunning': 'Installed but not running — turn on to restart the watcher.',
  'watch.detail.unsupported': 'Background watch service is not supported on this platform.',
  'watch.detail.fallback': 'Automatically sync when config files change.',

  // General Toasts & Errors
  'toast.synced': 'Synced to installed agents',
  'toast.syncFailed': 'Sync failed',
  'error.inspectFailed': 'Failed to inspect AgentSync state',

  // Overview View
  'overview.installedToolsAria': 'Installed agents',
  'overview.needsAttention': 'Needs attention',
  'overview.repoPlaceholder': '/path/to/repo',
  'overview.apply': 'Apply',
  'overview.cancelProjectFilter': 'Cancel project filter',
  'overview.clearProjectFilter': 'Clear project filter',
  'overview.globalOnly': 'Global only',
  'overview.startupContext': 'Startup Context · {runtime}',
  'overview.tokens': 'tokens',
  'overview.segment.global': 'Global rules',
  'overview.segment.overlay': '{runtime}-only',
  'overview.segment.repo': 'Project rules',
  'overview.segment.skills': '{count} Skills index',
  'overview.segment.mcp': '{count} MCP index',
  'overview.segment.mcpDeferred': '{count} MCP deferred',
  'overview.segment.mcpEager': '{count} MCP full schema',
  'overview.segmentTooltip': '{label}: ~{tokens} tokens',
  'overview.startupIndexNotePrefix': 'Skills and MCP counts reflect ',
  'overview.startupIndexNoteBold': 'startup index tokens',
  'overview.startupIndexNoteMiddle': ' (skill frontmatter descriptions and MCP tool schemas loaded at session start), not full ',
  'overview.startupIndexNoteSuffix': ' bodies.',
  'overview.activeInstructions': 'Active Instructions',
  'overview.editRules': 'Edit rules',
  'overview.noInstructions': 'No startup instructions configured yet.',
  'overview.activeSkills': 'Active Skills',
  'overview.skillsIndexSub': 'Startup index tokens (frontmatter description)',
  'overview.manage': 'Manage',
  'overview.noSkillsForRuntime': 'No skills enabled for {runtime}.',
  'overview.skillTokenTooltip': 'Startup index tokens (frontmatter description only)',
  'overview.activeMcp': 'Active MCP Servers',
  'overview.mcpIndexSub': '~{tokens} startup index tokens / server',
  'overview.noMcpForRuntime': 'No MCP servers enabled for {runtime}.',
  'overview.mcpMeasuredAll': 'Measured {tokens} tokens total (via tools/list)',
  'overview.mcpMeasuredPartial': 'Measured {measured} / {total} servers; others est. ~{fallback} tokens',
  'overview.mcpProbing': 'Probing MCP tool schemas...',
  'overview.probeMcpAria': 'Refresh MCP tool schema tokens',
  'overview.mcpToolCountTokens': '{count} tools · {tokens} tokens',
  'overview.mcpEstimatedTokens': '~{tokens} tokens (est.)',
  'overview.mcpDeferredSummary': 'Deferred by default · ~{startup} startup tokens ({full} full schema)',
  'overview.mcpEagerSummary': 'Loaded upfront · {startup} tokens total (via tools/list)',
  'overview.mcpDeferredNote': '{runtime} defers MCP tool schemas by default (full {full} tokens load on demand via tool search). Skill counts reflect frontmatter descriptions only, not full SKILL.md bodies.',
  'overview.mcpEagerNote': '{runtime} loads full MCP tool schemas upfront on every turn ({full} tokens). Skill counts reflect frontmatter descriptions only, not full SKILL.md bodies.',
  'overview.mcpDeferredRow': '{count} tools · ~{deferred} tokens',
  'overview.mcpFullHint': '(full {full})',

  // Docs View
  'docs.graphTitle': 'Document Knowledge Graph',
  'docs.graphSummary': '· {docs} docs · {edges} links',
  'docs.filterPlaceholder': 'Filter docs...',
  'docs.group.global': 'Global',
  'docs.group.overlay': 'Agent-specific',
  'docs.group.knowledge': 'Knowledge Docs ({count})',
  'docs.back': 'Back',
  'docs.forward': 'Forward',
  'docs.unsaved': '· Unsaved',
  'docs.save': 'Save',
  'docs.mode.read': 'Read',
  'docs.mode.edit': 'Edit',
  'docs.mode.split': 'Split',
  'docs.mode.graph': 'Graph',
  'docs.outline': 'Outline',
  'docs.links': 'Links ({count})',
  'docs.noHeadings': 'No headings',
  'docs.referencedBy': 'Referenced by ({count})',
  'docs.noBacklinks': 'No backlinks',
  'docs.linksTo': 'Links to ({count})',
  'docs.noOutlinks': 'No outgoing links',
  'docs.missingTag': '(missing)',
  'docs.brokenLinkTitle': 'Broken link: {target}',
  'docs.discardConfirm': 'Discard unsaved changes?',
  'docs.savedToast': 'Saved {path}',
  'docs.saveFailed': 'Save failed',
  'docs.loadFailed': 'Failed to load document',

  // Doc Graph View
  'graph.mode.hierarchy': 'Hierarchy ({count} hubs)',
  'graph.mode.hierarchyOne': 'Hierarchy (1 hub)',
  'graph.mode.focus': 'Focus Walk',
  'graph.mode.health': 'Health',
  'graph.stats.base': '{docs} docs · {edges} links',
  'graph.stats.orphanOne': ' · 1 orphan',
  'graph.stats.orphans': ' · {count} orphans',
  'graph.stats.broken': ' · {count} broken',
  'graph.entryPoint': 'Entry Point',
  'graph.linksCount': '{count} links',
  'graph.rootDesc': 'Global specification & routing root',
  'graph.toolOverlays': 'Agent Overlays ({count})',
  'graph.indexHubs': 'Index Hubs ({count})',
  'graph.hubLinked': '{title} · {count} linked',
  'graph.documents': 'Documents',
  'graph.focus': 'Focus',
  'graph.openIndex': 'Open index',
  'graph.filterLinkedPlaceholder': 'Filter linked documents...',
  'graph.noLinkedMatch': 'No linked documents match.',
  'graph.inOut': '{inCount} in · {outCount} out',
  'graph.jumpPlaceholder': 'Jump to any document...',
  'graph.noBacklinksHere': 'No other documents link here.',
  'graph.currentFocus': 'Current Focus',
  'graph.orphan': 'Orphan',
  'graph.backlinks': 'Backlinks',
  'graph.outlinks': 'Outlinks',
  'graph.openInReader': 'Open in Reader',
  'graph.noOutlinksHere': 'This document has no outgoing internal links.',
  'graph.brokenNotFound': 'Broken link · file not found',
  'graph.brokenLinksTitle': 'Broken Links ({count})',
  'graph.brokenLinksDesc': 'Relative Markdown links pointing to files that do not exist.',
  'graph.noBrokenLinks': 'No broken links found.',
  'graph.fixInDoc': 'Fix in doc',
  'graph.orphansTitle': 'Orphan Documents ({count})',
  'graph.orphansDesc': 'Documents with zero incoming links from AGENTS.md or any index.',
  'graph.noOrphans': 'Every document is reachable from the index.',
  'graph.open': 'Open',
  'graph.kind.root': 'root',
  'graph.kind.overlay': 'overlay',
  'graph.kind.index': 'index',
  'graph.kind.doc': 'doc',
  'graph.kind.missing': 'missing',

  // Skills & MCP View
  'skillsMcp.tab.skills': 'Skills ({count})',
  'skillsMcp.tab.mcp': 'MCP Servers ({count})',
  'skillsMcp.filterSkills': 'Filter skills...',
  'skillsMcp.filterMcp': 'Filter MCP servers...',
  'skillsMcp.allTools': 'All agents',
  'skillsMcp.skillsInfo':
    'Startup index tokens measure only the frontmatter description loaded into agent context, not the full SKILL.md body. Click a skill to manage per-agent availability, or pick a single agent above for inline toggles.',
  'skillsMcp.mcpInfo':
    'Startup index tokens are measured via MCP tools/list and cached locally (falling back to ~{tokens} tokens when unreachable). Secret env and header values are never displayed.',
  'skillsMcp.col.skill': 'Skill',
  'skillsMcp.col.startupIndex': 'Startup index',
  'skillsMcp.col.startupIndexSkillTitle': 'Startup frontmatter description tokens',
  'skillsMcp.col.startupIndexMcpTitle': 'Estimated startup tool schema tokens',
  'skillsMcp.col.availability': 'Availability',
  'skillsMcp.col.mcpServer': 'MCP Server',
  'skillsMcp.col.transport': 'Transport',
  'skillsMcp.emptySkills': 'No matching skills found.',
  'skillsMcp.emptyMcp': 'No matching MCP servers found.',
  'skillsMcp.allToolsCount': 'All agents ({count})',
  'skillsMcp.offFor': 'Off for {list}',
  'skillsMcp.toggleAria': 'Toggle {item} for {runtime}',
  'skillsMcp.toggleAllAria': 'Toggle {item} for all agents',
  'skillsMcp.deleteSkillAria': 'Delete skill {name}',
  'skillsMcp.deleteMcpAria': 'Delete MCP server {name}',
  'skillsMcp.deleteTitle': 'Delete {name}',
  'skillsMcp.noDescription': 'No description in frontmatter.',
  'skillsMcp.fullSkillSize': 'Full SKILL.md size',
  'skillsMcp.files': 'Files',
  'skillsMcp.enabledPerTool': 'Enabled per agent',
  'skillsMcp.openSkillMd': 'Open SKILL.md',
  'skillsMcp.delete': 'Delete',
  'skillsMcp.deleteServer': 'Delete server',
  'skillsMcp.mcpSheetDesc': '{transport} · ~{tokens} startup index tokens',
  'skillsMcp.endpointRedacted': 'Endpoint (redacted)',
  'skillsMcp.command': 'Command',
  'skillsMcp.envKeysRedacted': 'Environment keys (values redacted)',
  'skillsMcp.headerKeysRedacted': 'Header keys (values redacted)',
  'skillsMcp.deleteSkillConfirmTitle': 'Delete skill "{name}"?',
  'skillsMcp.deleteMcpConfirmTitle': 'Delete MCP server "{name}"?',
  'skillsMcp.deleteSkillConfirmDesc':
    'Removes "{name}" from your skills directory and syncs installed agents. A backup snapshot will be saved automatically so you can restore it from Sync & History.',
  'skillsMcp.deleteMcpConfirmDesc':
    'Removes "{name}" from mcp.json and syncs installed agents. A backup snapshot will be saved automatically so you can restore it from Sync & History.',
  'skillsMcp.managedByPrefix': 'Managed by ',
  'skillsMcp.managedBySuffix': '. Deleting removes the local copy until that owner reinstalls it.',
  'skillsMcp.cancel': 'Cancel',
  'skillsMcp.deleteSkillBtn': 'Delete skill',
  'skillsMcp.toastEnabled': 'Enabled {item} for {runtime}',
  'skillsMcp.toastDisabled': 'Disabled {item} for {runtime}',
  'skillsMcp.toastEnabledAll': 'Enabled {item} for all agents',
  'skillsMcp.toastDisabledAll': 'Disabled {item} for all agents',
  'skillsMcp.undo': 'Undo',
  'skillsMcp.undoFailed': 'Undo failed',
  'skillsMcp.policyUpdateFailed': 'Failed to update policy',
  'skillsMcp.deletedSkillBackup': 'Deleted skill "{name}" (backup saved)',
  'skillsMcp.deletedSkill': 'Deleted skill "{name}"',
  'skillsMcp.deletedMcpBackup': 'Deleted MCP server "{name}" (backup saved)',
  'skillsMcp.deletedMcp': 'Deleted MCP server "{name}"',
  'skillsMcp.deleteFailed': 'Failed to delete {name}',
  'skillsMcp.probeAll': 'Probe schemas',
  'skillsMcp.reprobe': 'Re-probe',
  'skillsMcp.probing': 'Probing...',
  'skillsMcp.toolsCount': '{count} tools',
  'skillsMcp.estimatedTag': 'est.',
  'skillsMcp.probeFailedTag': 'probe failed',
  'skillsMcp.toolsCol': 'Deferred index / Tools',
  'skillsMcp.fullSchemaCol': 'Full schema',
  'skillsMcp.notProbed': 'Not probed',
  'skillsMcp.includedTools': 'Exposed tools ({count})',
  'skillsMcp.mcpSheetDescMeasured': '{transport} · {count} tools · {tokens} measured startup index tokens',
  'skillsMcp.probeDoneToast': 'Updated MCP schema tokens ({measured} / {total} measured)',
  'skillsMcp.probeSingleDoneToast': 'Measured {name}: {count} tools ({tokens} tokens)',
  'skillsMcp.probeFailedToast': 'MCP probe failed',

  // Sync & History View
  'sync.previewTitle': 'Sync Preview',
  'sync.checking': 'Checking installed agents...',
  'sync.upToDate': 'All installed agents are up to date.',
  'sync.pendingOne': '1 pending item detected.',
  'sync.pendingMany': '{count} pending items detected.',
  'sync.recheck': 'Re-check',
  'sync.conflictTitle': 'Replace conflicting files?',
  'sync.conflictDesc': 'Existing conflicting files will be backed up into a recoverable snapshot before being replaced.',
  'sync.backupAndApply': 'Backup & Apply',
  'sync.resolveAndApply': 'Resolve & Apply',
  'sync.applySync': 'Apply Sync',
  'sync.group.instructions': 'Instructions',
  'sync.group.skills': 'Skills',
  'sync.group.mcp': 'MCP',
  'sync.showTargetsOne': 'Show 1 synced target',
  'sync.showTargetsMany': 'Show {count} synced targets',
  'sync.hideTargetsOne': 'Hide 1 synced target',
  'sync.hideTargetsMany': 'Hide {count} synced targets',
  'sync.allSynced': 'All synced',
  'sync.mergeDrafts': 'Merge Drafts ({count})',
  'sync.adoptTitle': 'Adopt merge draft?',
  'sync.adoptDesc': 'Replace AGENTS.md with {draft}? A backup snapshot is created automatically.',
  'sync.adopt': 'Adopt',
  'sync.backgroundWatch': 'Auto-sync',
  'sync.snapshots': 'Snapshots',
  'sync.noSnapshots': 'No backup snapshots yet.',
  'sync.filesOne': '· 1 file',
  'sync.filesMany': '· {count} files',
  'sync.rollbackTitle': 'Roll back to {stamp}?',
  'sync.rollbackDescOne': 'This restores 1 backed-up file from snapshot {stamp}.',
  'sync.rollbackDescMany': 'This restores {count} backed-up files from snapshot {stamp}.',
  'sync.rollbackConfirm': 'Roll Back',
  'sync.rollbackBtn': 'Rollback',
  'sync.mergeDraftNoticePrefix': 'A merge draft was created at ',
  'sync.mergeDraftNoticeSuffix': '.',
  'sync.checkFailed': 'Preview check failed',
  'sync.appliedToast': 'Sync applied',
  'sync.adoptedToast': 'Adopted {draft}',
  'sync.adoptFailed': 'Adopt failed',
  'sync.rolledBackToast': 'Rolled back to {stamp}',
  'sync.rollbackFailed': 'Rollback failed',
  'sync.status.ok': 'ok',
  'sync.status.linked': 'linked',
  'sync.status.updated': 'updated',
  'sync.status.copied': 'copied',
  'sync.status.created': 'created',
  'sync.status.restored': 'restored',
  'sync.status.would-update': 'would-update',
  'sync.status.would-create': 'would-create',
  'sync.status.would-link': 'would-link',
  'sync.status.warning': 'warning',
  'sync.status.conflict': 'conflict',
  'sync.status.error': 'error',
  'sync.status.skipped': 'skipped',
  'sync.status.unchanged': 'unchanged',
  'sync.status.missing': 'missing',
  'sync.status.mergeable': 'mergeable',
  'sync.status.replaceable': 'replaceable',
} as const

export type MessageKey = keyof typeof en

const MESSAGES: Record<Locale, Record<MessageKey, string>> = { en, zh }

export type TranslateFn = (key: MessageKey, params?: Record<string, string | number>) => string

interface I18nContextValue {
  locale: Locale
  setLocale: (next: Locale) => void
  t: TranslateFn
}

const I18nContext = createContext<I18nContextValue | null>(null)

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(getInitialLocale)

  useEffect(() => {
    document.documentElement.lang = locale === 'zh' ? 'zh-CN' : 'en'
    try {
      localStorage.setItem(STORAGE_KEY, locale)
    } catch {
      // ignore storage errors
    }
  }, [locale])

  const setLocale = useCallback((next: Locale) => {
    setLocaleState(next)
  }, [])

  const t = useCallback<TranslateFn>(
    (key, params) => {
      const template = MESSAGES[locale][key] ?? MESSAGES.en[key] ?? key
      if (!params) return template
      return template.replace(/\{(\w+)\}/g, (_, k: string) =>
        params[k] !== undefined ? String(params[k]) : `{${k}}`,
      )
    },
    [locale],
  )

  const value = useMemo(() => ({ locale, setLocale, t }), [locale, setLocale, t])

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useI18n(): I18nContextValue {
  const ctx = useContext(I18nContext)
  if (!ctx) {
    throw new Error('useI18n must be used within I18nProvider')
  }
  return ctx
}

export function formatWatchDetail(
  watch: { running?: boolean; installed?: boolean; disabled?: boolean; detail?: string } | undefined,
  t: TranslateFn,
): string {
  if (!watch) return t('watch.detail.fallback')
  const raw = (watch.detail || '').toLowerCase()
  if (raw === 'unsupported platform') return t('watch.detail.unsupported')
  if (watch.running || raw === 'running' || raw === 'enabled and started') {
    return t('watch.detail.running')
  }
  if (watch.disabled || raw === 'disabled') {
    return t('watch.detail.disabled')
  }
  if (raw === 'installed (not running)' || (watch.installed && !watch.running)) {
    return t('watch.detail.installedNotRunning')
  }
  if (raw === 'not installed') {
    return t('watch.detail.notInstalled')
  }
  return watch.detail || t('watch.detail.fallback')
}

export function formatSyncStatus(status: string, t: TranslateFn): string {
  const key = `sync.status.${status}` as MessageKey
  if (key in en) {
    return t(key)
  }
  return status
}

export function formatSyncDetail(detail: string, locale: Locale): string {
  if (!detail || locale !== 'zh') return detail
  let out = detail
  for (const [pattern, replacement] of ZH_SYNC_DETAIL_RULES) {
    out = out.replace(pattern, replacement)
  }
  return out
}

export function formatDocKind(kind: string, t: TranslateFn): string {
  const key = `graph.kind.${kind}` as MessageKey
  if (key in en) {
    return t(key)
  }
  return kind
}
