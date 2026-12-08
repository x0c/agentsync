import type {
  DeleteResourceResponse,
  DocEntry,
  DocFileResponse,
  DocGraphResponse,
  InspectResponse,
  MCPServerInspect,
  ResourcePolicy,
  RunReport,
  SyncPolicy,
  WatchServiceStatus,
} from './types'

async function requestJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
  })
  const text = await res.text()
  let data: unknown = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      throw new Error(res.ok ? 'Invalid JSON response' : text)
    }
  }
  if (!res.ok) {
    const msg =
      data && typeof data === 'object' && 'error' in data && typeof (data as { error: unknown }).error === 'string'
        ? (data as { error: string }).error
        : `Request failed (${res.status})`
    throw new Error(msg)
  }
  return data as T
}

export const api = {
  inspect(runtime?: string, repo?: string, signal?: AbortSignal): Promise<InspectResponse> {
    const params = new URLSearchParams()
    if (runtime) params.set('runtime', runtime)
    if (repo) params.set('repo', repo)
    const qs = params.toString()
    return requestJSON<InspectResponse>(`/api/inspect${qs ? `?${qs}` : ''}`, { signal })
  },

  async docGraph(): Promise<DocGraphResponse> {
    const res = await requestJSON<DocGraphResponse>('/api/docs/graph')
    return { ...res, nodes: res.nodes ?? [], edges: res.edges ?? [] }
  },

  listDocs(skill?: string): Promise<{ files: DocEntry[] }> {
    const qs = skill ? `?skill=${encodeURIComponent(skill)}` : ''
    return requestJSON<{ files: DocEntry[] }>(`/api/docs${qs}`)
  },

  readDoc(path: string, signal?: AbortSignal): Promise<DocFileResponse> {
    return requestJSON<DocFileResponse>(`/api/docs/file?path=${encodeURIComponent(path)}`, { signal })
  },

  writeDoc(path: string, content: string): Promise<{ ok: boolean; path: string; bytes: number; modTime: string }> {
    return requestJSON('/api/docs/file', {
      method: 'PUT',
      body: JSON.stringify({ path, content }),
    })
  },

  savePolicy(policy: SyncPolicy): Promise<{ ok: boolean; policy: SyncPolicy }> {
    return requestJSON('/api/policy', {
      method: 'PUT',
      body: JSON.stringify(policy),
    })
  },

  deleteSkill(name: string): Promise<DeleteResourceResponse> {
    return requestJSON<DeleteResourceResponse>(`/api/skills/${encodeURIComponent(name)}`, {
      method: 'DELETE',
    })
  },

  deleteMcp(name: string): Promise<DeleteResourceResponse> {
    return requestJSON<DeleteResourceResponse>(`/api/mcp/${encodeURIComponent(name)}`, {
      method: 'DELETE',
    })
  },

  probeMcp(name?: string): Promise<{ ok: boolean; servers: MCPServerInspect[] }> {
    return requestJSON<{ ok: boolean; servers: MCPServerInspect[] }>('/api/mcp/probe', {
      method: 'POST',
      body: JSON.stringify(name ? { name } : {}),
    })
  },

  syncCheck(): Promise<RunReport> {
    return requestJSON<RunReport>('/api/sync/check', { method: 'POST', body: '{}' })
  },

  syncApply(force = false): Promise<RunReport> {
    return requestJSON<RunReport>('/api/sync/apply', {
      method: 'POST',
      body: JSON.stringify({ force }),
    })
  },

  syncAdopt(draft: string): Promise<{ ok: boolean }> {
    return requestJSON('/api/sync/adopt', {
      method: 'POST',
      body: JSON.stringify({ draft }),
    })
  },

  syncRollback(stamp: string): Promise<{ ok: boolean }> {
    return requestJSON('/api/sync/rollback', {
      method: 'POST',
      body: JSON.stringify({ stamp }),
    })
  },

  setWatch(action: 'enable' | 'disable'): Promise<WatchServiceStatus> {
    return requestJSON<WatchServiceStatus>('/api/watch', {
      method: 'POST',
      body: JSON.stringify({ action }),
    })
  },
}

const RUNTIME_LABELS: Record<string, string> = {
  claude: 'Claude Code',
  codex: 'Codex',
  cursor: 'Cursor',
  antigravity: 'Antigravity',
  pi: 'Pi',
  opencode: 'OpenCode',
  windsurf: 'Windsurf',
  'kimi-code': 'Kimi Code',
  agents: 'Agents',
}

export function formatRuntimeName(name: string): string {
  const key = name.toLowerCase()
  return RUNTIME_LABELS[key] ?? name.charAt(0).toUpperCase() + name.slice(1)
}

export function formatTokens(n: number): string {
  if (n >= 1000) {
    return `${(n / 1000).toFixed(1)}k`
  }
  return String(n)
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

export function clonePolicy(policy: SyncPolicy): SyncPolicy {
  return JSON.parse(JSON.stringify(policy)) as SyncPolicy
}

export function applyPolicyToggle(
  current: SyncPolicy,
  kind: 'skills' | 'mcp',
  itemName: string,
  runtimeName: string,
  enable: boolean,
): SyncPolicy {
  const next = clonePolicy(current)
  if (!next.version) next.version = 1
  const section: ResourcePolicy = next[kind] ?? { default: 'allow', targets: {} }
  const targets = section.targets ?? {}
  const targetKey = Object.keys(targets).find((k) => k.toLowerCase() === runtimeName.toLowerCase()) ?? runtimeName
  const tp = {
    allow: [...(targets[targetKey]?.allow ?? [])],
    deny: [...(targets[targetKey]?.deny ?? [])],
  }

  const removeName = (list: string[]) => list.filter((x) => x.toLowerCase() !== itemName.toLowerCase())
  const hasName = (list: string[]) => list.some((x) => x.toLowerCase() === itemName.toLowerCase())

  const isAllowlist = tp.allow.length > 0 || (section.default ?? 'allow').toLowerCase() === 'deny'
  if (isAllowlist) {
    if (enable) {
      if (!hasName(tp.allow)) tp.allow.push(itemName)
      tp.deny = removeName(tp.deny)
    } else {
      tp.allow = removeName(tp.allow)
      if (!hasName(tp.deny)) tp.deny.push(itemName)
    }
  } else {
    if (enable) {
      tp.deny = removeName(tp.deny)
    } else {
      if (!hasName(tp.deny)) tp.deny.push(itemName)
    }
  }

  if (tp.allow.length === 0 && tp.deny.length === 0) {
    delete targets[targetKey]
  } else {
    targets[targetKey] = tp
  }
  section.targets = targets
  next[kind] = section
  return next
}

export function applyPolicyToggleAll(
  current: SyncPolicy,
  kind: 'skills' | 'mcp',
  itemName: string,
  runtimeNames: string[],
  enable: boolean,
): SyncPolicy {
  let next = clonePolicy(current)
  for (const rt of runtimeNames) {
    next = applyPolicyToggle(next, kind, itemName, rt, enable)
  }
  return next
}
