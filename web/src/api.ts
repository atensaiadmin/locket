export interface Instance {
  name: string
  port: string
  domain: string
  health: {
    healthy: boolean
    message?: string
    checked_at: string
  }
  ops: {
    version: string
    uptime_seconds: number
    disk_bytes: number
    disk_available: boolean
    last_backup: string
    backup_count: number
  }
}

export interface HealthPoint {
  time: string
  healthy: boolean
}

export async function fetchHistory(name: string): Promise<HealthPoint[]> {
  const res = await fetch(`/api/history/${name}`, withAuth())
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json()
}

// ---- auth ----------------------------------------------------------------

const KEY_STORAGE = 'locket.accessKey'

export function getStoredKey(): string {
  try {
    return localStorage.getItem(KEY_STORAGE) ?? ''
  } catch {
    return ''
  }
}

export function storeKey(key: string): void {
  try {
    localStorage.setItem(KEY_STORAGE, key)
  } catch {
    /* ignore */
  }
}

export function clearStoredKey(): void {
  try {
    localStorage.removeItem(KEY_STORAGE)
  } catch {
    /* ignore */
  }
}

function withAuth(init?: RequestInit): RequestInit {
  const key = getStoredKey()
  const headers: Record<string, string> = {}
  if (init?.headers) {
    Object.assign(headers, init.headers)
  }
  if (key) headers['Authorization'] = `Bearer ${key}`
  return { ...init, headers }
}

export interface AuthStatus {
  setup_required: boolean
  authenticated: boolean
}

export async function fetchAuthStatus(): Promise<AuthStatus> {
  // Send the stored key so a page refresh keeps you logged in (the server only
  // reports authenticated=true when a valid Bearer token is present).
  const res = await fetch('/api/auth/status', withAuth())
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json()
}

export async function setupKey(key: string): Promise<void> {
  const res = await fetch('/api/auth/setup', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ key }),
  })
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
}

export async function loginKey(key: string): Promise<void> {
  const res = await fetch('/api/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ key }),
  })
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
}

// ---- data ----------------------------------------------------------------

export async function fetchInstances(): Promise<Instance[]> {
  const res = await fetch('/api/instances', withAuth())
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    const err = new Error(body?.error ?? `HTTP ${res.status}`) as Error & { hint?: string }
    err.hint = body?.hint
    throw err
  }
  return res.json()
}

export type Action = 'deploy' | 'restart'

export async function runAction(name: string, action: Action): Promise<string> {
  const res = await fetch(`/api/instances/${name}/${action}`, withAuth({ method: 'POST' }))
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    // Attach the script's own output so the UI can show the real failure detail,
    // not just a terse message like "exit status 1".
    const err = new Error(body?.error ?? `HTTP ${res.status}`) as Error & { output?: string }
    err.output = body?.output
    throw err
  }
  const data = await res.json()
  return data.output ?? ''
}

export async function suggestPort(): Promise<string> {
  const res = await fetch('/api/projects/suggest-port', withAuth())
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  const data = await res.json()
  return String(data.port)
}

export interface CreatedInstance {
  name: string
  port: string
  domain: string
}

export interface CreatedSuperuser {
  email: string
  generated: boolean
  /** Present only when Locket generated the password — shown once, never stored. */
  password?: string
}

export interface CreatedSchema {
  id: string
  title: string
  collections: string[]
}

export interface CreateProjectResult {
  ok: boolean
  output: string
  instance?: CreatedInstance
  superuser?: CreatedSuperuser
  schema?: CreatedSchema
}

export interface SchemaTemplate {
  id: string
  title: string
  description: string
  collections: string[]
}

export async function fetchSchemas(): Promise<SchemaTemplate[]> {
  const res = await fetch('/api/schemas', withAuth())
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json()
}

export async function createProject(
  name: string,
  port: string,
  domain: string,
  superuserEmail = '',
  superuserPassword = '',
  template = '',
): Promise<CreateProjectResult> {
  const res = await fetch('/api/projects', withAuth({
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name,
      port,
      domain,
      superuser_email: superuserEmail,
      superuser_password: superuserPassword,
      template,
    }),
  }))
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    const err = new Error(body?.error ?? `HTTP ${res.status}`) as Error & { output?: string }
    err.output = body?.output // attach the script's own output so the UI can show it
    throw err
  }
  return res.json()
}

export interface DNSCheckResult {
  domain: string
  resolves: boolean
  matches_server: boolean
  addresses: string[]
  server_ip: string
  error?: string
}

export async function dnsCheck(domain: string): Promise<DNSCheckResult> {
  const res = await fetch(`/api/dns-check?domain=${encodeURIComponent(domain)}`, withAuth())
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
  return res.json()
}

export interface LogsResult {
  available: boolean
  lines: string[]
  message?: string
}

export async function fetchLogs(
  name: string,
  lines: number,
  level: string,
): Promise<LogsResult> {
  const res = await fetch(`/api/instances/${name}/logs?lines=${lines}&level=${level}`, withAuth())
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
  return res.json()
}

export interface VersionInfo {
  version: string
  latest: string
  update_available: boolean
}

export interface SettingsInfo {
  version: string
  config: string
  pbhome: string
  install_dir: string
  auth_file: string
  auth_source: 'env' | 'file' | 'none'
  demo?: boolean
}

export async function fetchSettings(): Promise<SettingsInfo> {
  const res = await fetch('/api/settings', withAuth())
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json()
}

export async function changeAccessKey(current: string, next: string): Promise<void> {
  const res = await fetch(
    '/api/auth/change-key',
    withAuth({
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ current, next }),
    }),
  )
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
}

export async function startUpdate(): Promise<void> {
  const res = await fetch('/api/update', withAuth({ method: 'POST' }))
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
}

export async function fetchVersion(): Promise<VersionInfo> {
  const res = await fetch('/api/version', withAuth())
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json()
}

// ---- backups ---------------------------------------------------------------

export interface Backup {
  key: string
  size: number
  modified: string
}

export interface BackupSchedule {
  cron: string
  cronMaxKeep: number
}

export interface BackupsInfo {
  available: boolean
  message?: string
  backups: Backup[]
  schedule: BackupSchedule
  dir?: string
}

export interface CreateBackupResult {
  ok: boolean
  output: string
  backup: Backup
  message?: string
}

export async function fetchBackups(name: string): Promise<BackupsInfo> {
  const res = await fetch(`/api/instances/${name}/backups`, withAuth())
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
  return res.json()
}

export async function createBackup(name: string): Promise<CreateBackupResult> {
  const res = await fetch(`/api/instances/${name}/backups`, withAuth({ method: 'POST' }))
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
  return res.json()
}

export async function setBackupSchedule(
  name: string,
  cron: string,
  cronMaxKeep: number,
): Promise<{ schedule: BackupSchedule; message: string }> {
  const res = await fetch(
    `/api/instances/${name}/backups/schedule`,
    withAuth({
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ cron, cronMaxKeep }),
    }),
  )
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
  return res.json()
}

export async function restoreBackup(name: string, key: string): Promise<string> {
  const res = await fetch(
    `/api/instances/${name}/backups/${encodeURIComponent(key)}/restore`,
    withAuth({ method: 'POST' }),
  )
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    const err = new Error(body?.error ?? `HTTP ${res.status}`) as Error & { output?: string }
    err.output = body?.output
    throw err
  }
  const data = await res.json()
  return data.output ?? ''
}

// Download goes through Locket (Bearer auth header), then saves the zip.
export async function downloadBackup(name: string, key: string): Promise<void> {
  const res = await fetch(
    `/api/instances/${name}/backups/${encodeURIComponent(key)}/download`,
    withAuth(),
  )
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = key
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  setTimeout(() => URL.revokeObjectURL(url), 5000)
}

// ---- PocketBase binary version / upgrade ----------------------------------

export interface PocketBaseVersionInfo {
  installed: string
  latest: string
  update_available: boolean
  error?: string
}

export interface PBUpgradeJob {
  from: string
  to: string
  running: boolean
  done: boolean
  ok: boolean
  error?: string
  log: string[]
  instances?: string[]
  started_at?: string
  finished_at?: string
}

export async function fetchPocketBaseVersion(): Promise<PocketBaseVersionInfo> {
  const res = await fetch('/api/pocketbase/version', withAuth())
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json()
}

export async function startPocketBaseUpgrade(version: string): Promise<PBUpgradeJob> {
  const res = await fetch(
    '/api/pocketbase/upgrade',
    withAuth({
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ version }),
    }),
  )
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
  return res.json()
}

export async function fetchPocketBaseUpgrade(): Promise<PBUpgradeJob> {
  const res = await fetch('/api/pocketbase/upgrade', withAuth())
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json()
}
