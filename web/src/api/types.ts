export interface WatchServiceStatus {
  platform: string
  installed: boolean
  running: boolean
  disabled?: boolean
  executable?: string
  servicePath?: string
  detail: string
}

export interface RuntimeInspect {
  name: string
  installed: boolean
  instructionPath?: string
  instructionMode?: string
  instructionStatus?: string
  instructionDetail?: string
  hasOverlay: boolean
  overlayPath?: string
  overlayBytes?: number
  skillPath?: string
  skillStatus?: string
  skillDetail?: string
  mcpPath?: string
  mcpDialect?: string
  mcpFormat?: string
  mcpStatus?: string
  mcpDetail?: string
  warnings?: string[]
}

export interface SkillInspect {
  name: string
  dirPath: string
  skillFilePath: string
  frontmatterName?: string
  description?: string
  descriptionBytes: number
  descriptionTokens: number
  totalBytes: number
  hasReferences: boolean
  hasScripts: boolean
  hasAssets: boolean
  managedOwner?: string
  deniedRuntimes?: string[]
}

export interface MCPToolInspect {
  name: string
  description?: string
  tokens: number
}

export interface MCPServerInspect {
  name: string
  transport: string
  command?: string
  args?: string[]
  url?: string
  envKeys?: string[]
  headerKeys?: string[]
  deniedRuntimes?: string[]
  toolCount?: number
  schemaTokens?: number
  deferredTokens?: number
  tokensSource?: 'measured' | 'estimated' | 'error'
  probedAt?: string
  probeError?: string
  tools?: MCPToolInspect[]
}

export interface TargetPolicy {
  allow?: string[]
  deny?: string[]
}

export interface ResourcePolicy {
  default?: string
  targets?: Record<string, TargetPolicy>
}

export interface SyncPolicy {
  version: number
  mcp: ResourcePolicy
  skills: ResourcePolicy
  piMCP?: string
}

export interface BackupSessionInspect {
  stamp: string
  path: string
  entryCount: number
  originals?: string[]
}

export interface EffectiveContextInspect {
  runtime: string
  repoPath?: string
  globalBytes: number
  globalTokens: number
  overlayBytes: number
  overlayTokens: number
  repoBytes: number
  repoTokens: number
  skillsDescriptionTokens: number
  estimatedMcpTokens: number
  fullMcpSchemaTokens?: number
  mcpLoadMode?: 'deferred' | 'eager'
  measuredMcpCount?: number
  effectiveMcpToolCount?: number
  totalEstimatedTokens: number
  antigravityParts?: number
  windsurfChars?: number
  warnings?: string[]
  assembledInstructions: string
  effectiveSkills: string[]
  filteredSkills: string[]
  effectiveMcp: string[]
  filteredMcp: string[]
}

export interface InspectResponse {
  configRoot: string
  displayConfigRoot: string
  mcpIndexTokensPerServer: number
  version: string
  sourcePath: string
  sourceExists: boolean
  sourceBytes: number
  sourceTokens: number
  watch: WatchServiceStatus
  runtimes: RuntimeInspect[]
  skills: SkillInspect[]
  mcpServers: MCPServerInspect[]
  policy: SyncPolicy
  backups: BackupSessionInspect[]
  mergeDrafts: string[]
  effectiveContext?: EffectiveContextInspect
}

export interface DocEntry {
  path: string
  name: string
  category: 'global' | 'overlay' | 'docs' | 'skill'
  size: number
  modTime: string
}

export interface DocFileResponse {
  path: string
  content: string
  bytes: number
  modTime: string
}

export interface TargetResult {
  path: string
  status: string
  detail?: string
}

export interface RunReport {
  source: string
  results?: TargetResult[]
  skillResults?: TargetResult[]
  mcpResults?: TargetResult[]
  mergeDraft?: string
  backups?: string[]
  repositories?: number
}

export interface GraphNode {
  id: string
  label: string
  kind: 'root' | 'overlay' | 'index' | 'doc' | 'missing'
  size: number
  inDegree: number
  outDegree: number
  orphan: boolean
}

export interface GraphEdge {
  source: string
  target: string
  broken: boolean
}

export interface GraphStats {
  totalDocs: number
  totalEdges: number
  orphanCount: number
  brokenCount: number
}

export interface DocGraphResponse {
  nodes: GraphNode[]
  edges: GraphEdge[]
  stats: GraphStats
}

export interface DeleteResourceResponse {
  ok: boolean
  action: string
  name: string
  backupStamp?: string
  policyUpdated?: boolean
  synced?: boolean
  managedOwner?: string
}
