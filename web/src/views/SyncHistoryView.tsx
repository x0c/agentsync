import {
  Badge,
  Button,
  ConfirmAction,
  LoadingButton,
  Notice,
  Panel,
  Skeleton,
  StatusDot,
  Switch,
  toast,
} from '@x0c/ui'
import { ChevronDown, ChevronRight, RefreshCw, RotateCcw } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { api } from '../api/client'
import type { InspectResponse, RunReport, TargetResult } from '../api/types'
import { formatSyncDetail, formatSyncStatus, formatWatchDetail, useI18n } from '../i18n'

interface SyncHistoryViewProps {
  data: InspectResponse | null
  watchBusy: boolean
  onToggleWatch: (enable: boolean) => Promise<void>
  onRefresh: () => void
}

function statusTone(status: string): 'success' | 'warning' | 'danger' | 'neutral' {
  switch (status) {
    case 'ok':
    case 'linked':
    case 'updated':
    case 'copied':
    case 'created':
    case 'restored':
      return 'success'
    case 'would-update':
    case 'would-create':
    case 'would-link':
    case 'missing':
    case 'mergeable':
    case 'replaceable':
    case 'warning':
      return 'warning'
    case 'conflict':
    case 'error':
      return 'danger'
    default:
      return 'neutral'
  }
}

function displayPath(rawPath: string, configRoot?: string, displayConfigRoot?: string): string {
  if (!rawPath) return rawPath
  if (configRoot && displayConfigRoot && displayConfigRoot.startsWith('~')) {
    const idx = configRoot.indexOf('/.config/')
    if (idx > 0) {
      const homePrefix = configRoot.slice(0, idx)
      if (rawPath.startsWith(homePrefix + '/')) {
        return '~' + rawPath.slice(homePrefix.length)
      }
    }
  }
  return rawPath.replace(/^\/(?:Users|home)\/[^/]+\//, '~/')
}

export function SyncHistoryView({ data, watchBusy, onToggleWatch, onRefresh }: SyncHistoryViewProps) {
  const { locale, t } = useI18n()
  const [checkReport, setCheckReport] = useState<RunReport | null>(null)
  const [checking, setChecking] = useState(true)
  const [applying, setApplying] = useState(false)
  const [expandedBackup, setExpandedBackup] = useState<string | null>(null)
  const [showAllTargets, setShowAllTargets] = useState(false)

  const runCheck = useCallback(async () => {
    setChecking(true)
    try {
      const rep = await api.syncCheck()
      setCheckReport(rep)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('sync.checkFailed'))
    } finally {
      setChecking(false)
    }
  }, [t])

  useEffect(() => {
    void runCheck()
  }, [runCheck])

  const allResults: Array<{ group: string; item: TargetResult }> = [
    ...(checkReport?.results ?? []).map((item) => ({ group: t('sync.group.instructions'), item })),
    ...(checkReport?.skillResults ?? []).map((item) => ({ group: t('sync.group.skills'), item })),
    ...(checkReport?.mcpResults ?? []).map((item) => ({ group: t('sync.group.mcp'), item })),
  ]

  const pendingItems = allResults.filter(
    ({ item }) =>
      item.status !== 'ok' &&
      item.status !== 'skipped' &&
      item.status !== 'unchanged' &&
      !item.status.startsWith('not-installed'),
  )
  const hasConflicts = allResults.some(
    ({ item }) => item.status === 'conflict' || item.status === 'mergeable' || item.status === 'replaceable',
  )
  const watchUnsupported = (data?.watch.detail || '').toLowerCase() === 'unsupported platform'

  const handleApply = async (force = false) => {
    if (applying) return
    setApplying(true)
    try {
      await api.syncApply(force)
      toast.success(t('sync.appliedToast'))
      await runCheck()
      onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('toast.syncFailed'))
    } finally {
      setApplying(false)
    }
  }

  const handleAdopt = async (draft: string) => {
    const shownDraft = displayPath(draft, data?.configRoot, data?.displayConfigRoot)
    try {
      await api.syncAdopt(draft)
      toast.success(t('sync.adoptedToast', { draft: shownDraft }))
      await runCheck()
      onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('sync.adoptFailed'))
    }
  }

  const handleRollback = async (stamp: string) => {
    try {
      await api.syncRollback(stamp)
      toast.success(t('sync.rolledBackToast', { stamp }))
      await runCheck()
      onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('sync.rollbackFailed'))
    }
  }

  const previewSummary = checking
    ? t('sync.checking')
    : pendingItems.length === 0
      ? t('sync.upToDate')
      : pendingItems.length === 1
        ? t('sync.pendingOne')
        : t('sync.pendingMany', { count: pendingItems.length })

  return (
    <div className="flex flex-col gap-5">
      {/* Dry-Run Sync Preview */}
      <Panel flush className="mb-0">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-3.5">
          <div>
            <h2 className="text-sm font-semibold">{t('sync.previewTitle')}</h2>
            <p className="text-xs text-muted-foreground">{previewSummary}</p>
          </div>
          <div className="flex items-center gap-2">
            <Button type="button" variant="outline" size="sm" className="h-8 gap-1.5" onClick={runCheck} disabled={checking}>
              <RefreshCw className={`h-3.5 w-3.5 ${checking ? 'animate-spin' : ''}`} />
              {t('sync.recheck')}
            </Button>
            {hasConflicts ? (
              <ConfirmAction
                title={t('sync.conflictTitle')}
                description={t('sync.conflictDesc')}
                confirmLabel={t('sync.backupAndApply')}
                cancelLabel={t('skillsMcp.cancel')}
                onConfirm={() => handleApply(true)}
                trigger={
                  <LoadingButton size="sm" className="h-8" pending={applying}>
                    {t('sync.resolveAndApply')}
                  </LoadingButton>
                }
              />
            ) : (
              <LoadingButton size="sm" className="h-8" pending={applying} onClick={() => handleApply(false)}>
                {t('sync.applySync')}
              </LoadingButton>
            )}
          </div>
        </div>

        <div className="divide-y divide-border text-xs">
          {checking && !checkReport ? (
            <div className="space-y-2 p-5">
              <Skeleton className="h-5 w-full" />
              <Skeleton className="h-5 w-4/5" />
            </div>
          ) : pendingItems.length > 0 ? (
            pendingItems.map(({ group, item }, idx) => {
              const shownPath = displayPath(item.path, data?.configRoot, data?.displayConfigRoot)
              const formattedDetail = item.detail ? formatSyncDetail(item.detail, locale) : ''
              return (
                <div key={`${group}-${item.path}-${idx}`} className="flex items-start justify-between gap-3 px-5 py-2.5 sm:items-center">
                  <div className="flex min-w-0 flex-1 items-start gap-2.5 sm:items-center">
                    <Badge variant="outline" className="min-w-[76px] shrink-0 justify-center text-[10px] font-normal">
                      {group}
                    </Badge>
                    <div className="min-w-0 flex-1">
                      <div className="truncate font-mono text-foreground" title={shownPath}>
                        {shownPath}
                      </div>
                      {formattedDetail && (
                        <div className="mt-0.5 truncate text-[11px] text-muted-foreground md:hidden" title={formattedDetail}>
                          {formattedDetail}
                        </div>
                      )}
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-2.5 text-muted-foreground">
                    {formattedDetail && (
                      <span
                        className="hidden max-w-[360px] truncate md:inline xl:max-w-[520px]"
                        title={formattedDetail}
                      >
                        {formattedDetail}
                      </span>
                    )}
                    <StatusDot tone={statusTone(item.status)}>{formatSyncStatus(item.status, t)}</StatusDot>
                  </div>
                </div>
              )
            })
          ) : (() => {
            const installedTargets = allResults.filter(({ item }) => item.status !== 'skipped')
            const toggleLabel = showAllTargets
              ? installedTargets.length === 1
                ? t('sync.hideTargetsOne')
                : t('sync.hideTargetsMany', { count: installedTargets.length })
              : installedTargets.length === 1
                ? t('sync.showTargetsOne')
                : t('sync.showTargetsMany', { count: installedTargets.length })
            return (
              <div>
                <button
                  type="button"
                  onClick={() => setShowAllTargets((v) => !v)}
                  className="flex w-full items-center justify-between px-5 py-3 text-left text-muted-foreground transition-colors hover:bg-accent/40 hover:text-foreground"
                >
                  <span className="flex items-center gap-2">
                    {showAllTargets ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                    <span>{toggleLabel}</span>
                  </span>
                  <StatusDot tone="success">{t('sync.allSynced')}</StatusDot>
                </button>
                {showAllTargets && (
                  <div className="divide-y divide-border border-t border-border">
                    {installedTargets.map(({ group, item }, idx) => {
                      const shownPath = displayPath(item.path, data?.configRoot, data?.displayConfigRoot)
                      const formattedDetail = item.detail ? formatSyncDetail(item.detail, locale) : ''
                      return (
                        <div key={`${group}-${item.path}-${idx}`} className="flex items-center justify-between gap-4 px-5 py-2.5">
                          <div className="flex min-w-0 items-center gap-2.5">
                            <Badge variant="outline" className="min-w-[76px] shrink-0 justify-center text-[10px] font-normal">
                              {group}
                            </Badge>
                            <span className="truncate font-mono text-foreground" title={shownPath}>
                              {shownPath}
                            </span>
                          </div>
                          <div className="flex shrink-0 items-center gap-2.5 text-muted-foreground">
                            {formattedDetail && (
                              <span className="hidden max-w-[240px] truncate md:inline" title={formattedDetail}>
                                {formattedDetail}
                              </span>
                            )}
                            <StatusDot tone={statusTone(item.status)}>{formatSyncStatus(item.status, t)}</StatusDot>
                          </div>
                        </div>
                      )
                    })}
                  </div>
                )}
              </div>
            )
          })()}
        </div>
      </Panel>

      {/* Merge Drafts (only shown when present) */}
      {data?.mergeDrafts && data.mergeDrafts.length > 0 && (
        <Panel flush className="mb-0">
          <div className="border-b border-border px-5 py-3.5">
            <h2 className="text-sm font-semibold">{t('sync.mergeDrafts', { count: data.mergeDrafts.length })}</h2>
          </div>
          <div className="divide-y divide-border text-xs">
            {data.mergeDrafts.map((draft) => {
              const shownDraft = displayPath(draft, data?.configRoot, data?.displayConfigRoot)
              return (
                <div key={draft} className="flex items-center justify-between gap-3 px-5 py-3">
                  <span className="min-w-0 break-all font-mono sm:truncate" title={shownDraft}>
                    {shownDraft}
                  </span>
                  <ConfirmAction
                    title={t('sync.adoptTitle')}
                    description={t('sync.adoptDesc', { draft: shownDraft })}
                    confirmLabel={t('sync.adopt')}
                    cancelLabel={t('skillsMcp.cancel')}
                    onConfirm={() => handleAdopt(draft)}
                    trigger={
                      <Button size="sm" variant="outline" className="h-7 shrink-0">
                        {t('sync.adopt')}
                      </Button>
                    }
                  />
                </div>
              )
            })}
          </div>
        </Panel>
      )}

      {/* Background Watch */}
      <Panel flush className="mb-0">
        <div className="flex items-center justify-between gap-4 px-5 py-3.5">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className="text-sm font-semibold">{t('sync.backgroundWatch')}</span>
              <StatusDot tone={data?.watch.running ? 'success' : 'neutral'} className="text-xs">
                {data?.watch.running ? t('watch.activeDesc') : t('watch.offDesc')}
              </StatusDot>
            </div>
            <p className="mt-0.5 text-xs text-muted-foreground">
              {formatWatchDetail(data?.watch, t)}
            </p>
            {data?.watch.servicePath && (
              <p className="mt-1 truncate font-mono text-[11px] text-muted-foreground/80">
                {displayPath(data.watch.servicePath, data.configRoot, data.displayConfigRoot)}
              </p>
            )}
          </div>
          <Switch
            checked={Boolean(data?.watch.running)}
            disabled={watchBusy || !data || watchUnsupported}
            aria-label={t('watch.toggleAria')}
            onCheckedChange={(checked) => void onToggleWatch(checked)}
          />
        </div>
      </Panel>

      {/* Snapshots / Backups */}
      <Panel flush className="mb-0">
        <div className="border-b border-border px-5 py-3.5">
          <h2 className="text-sm font-semibold">
            {t('sync.snapshots')}{' '}
            <span className="font-normal text-muted-foreground">({data?.backups.length ?? 0})</span>
          </h2>
        </div>
        <div className="divide-y divide-border text-xs">
          {!data?.backups || data.backups.length === 0 ? (
            <div className="px-5 py-6 text-muted-foreground">{t('sync.noSnapshots')}</div>
          ) : (
            data.backups.map((b) => {
              const open = expandedBackup === b.stamp
              return (
                <div key={b.stamp} className="px-5 py-3">
                  <div className="flex items-center justify-between gap-3">
                    <button
                      type="button"
                      onClick={() => setExpandedBackup(open ? null : b.stamp)}
                      className="flex items-center gap-2 text-left font-medium text-foreground"
                    >
                      {open ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                      <span className="font-mono">{b.stamp}</span>
                      <span className="font-normal text-muted-foreground">
                        {b.entryCount === 1 ? t('sync.filesOne') : t('sync.filesMany', { count: b.entryCount })}
                      </span>
                    </button>

                    <ConfirmAction
                      title={t('sync.rollbackTitle', { stamp: b.stamp })}
                      description={
                        b.entryCount === 1
                          ? t('sync.rollbackDescOne', { stamp: b.stamp })
                          : t('sync.rollbackDescMany', { count: b.entryCount, stamp: b.stamp })
                      }
                      confirmLabel={t('sync.rollbackConfirm')}
                      cancelLabel={t('skillsMcp.cancel')}
                      destructive
                      onConfirm={() => handleRollback(b.stamp)}
                      trigger={
                        <Button type="button" variant="outline" size="sm" className="h-7 gap-1">
                          <RotateCcw className="h-3 w-3" />
                          {t('sync.rollbackBtn')}
                        </Button>
                      }
                    />
                  </div>
                  {open && b.originals && b.originals.length > 0 && (
                    <div className="mt-2.5 space-y-1 pl-6 font-mono text-[11px] text-muted-foreground">
                      {b.originals.map((orig) => (
                        <div key={displayPath(orig, data?.configRoot, data?.displayConfigRoot)} className="truncate">
                          {displayPath(orig, data?.configRoot, data?.displayConfigRoot)}
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )
            })
          )}
        </div>
      </Panel>

      {checkReport?.mergeDraft && (
        <Notice tone="warning">
          {t('sync.mergeDraftNoticePrefix')}
          <code className="font-mono">{checkReport.mergeDraft}</code>
          {t('sync.mergeDraftNoticeSuffix')}
        </Notice>
      )}
    </div>
  )
}
