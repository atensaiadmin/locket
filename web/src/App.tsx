import { useEffect, useRef, useState } from 'react'
import {
  fetchInstances,
  fetchVersion,
  fetchHistory,
  runAction,
  startUpdate,
  fetchAuthStatus,
  fetchSettings,
  fetchPocketBaseVersion,
  storeKey,
  clearStoredKey,
  type Instance,
  type HealthPoint,
  type VersionInfo,
  type CreateProjectResult,
  type PocketBaseVersionInfo,
} from './api'
import { Button } from './components/Button'
import { StatusDot } from './components/StatusDot'
import { LogsDrawer } from './components/LogsDrawer'
import { AuthGate } from './components/AuthGate'
import { Sparkline } from './components/Sparkline'
import { NewProjectModal } from './components/NewProjectModal'
import { ConnectCard } from './components/ConnectCard'
import { BackupsModal } from './components/BackupsModal'
import { PocketBaseUpgradeModal } from './components/PocketBaseUpgradeModal'
import { SettingsModal } from './components/SettingsModal'
import locketIcon from './assets/icon2.svg'

function fmtUptime(s: number): string {
  if (!s) return '–'
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d > 0) return `${d}d ${h}h`
  if (h > 0) return `${h}h ${m}m`
  return `${m}m`
}

// Condense a health-check error into a short, human reason for the card.
function shortReason(msg: string): string {
  const m = msg.toLowerCase()
  if (m.includes('connection refused')) return 'connection refused — is PocketBase running?'
  if (m.includes('timeout') || m.includes('deadline exceeded')) return 'timed out'
  if (m.includes('no such host')) return 'unknown host'
  return msg
}

function fmtClock(iso: string): string {
  const d = new Date(iso)
  if (isNaN(d.getTime())) return ''
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function fmtBytes(b: number): string {
  if (!b) return '–'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let n = b
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024
    i++
  }
  return `${n.toFixed(n >= 100 || i === 0 ? 0 : 1)} ${units[i]}`
}

export default function App() {
  const [instances, setInstances] = useState<Instance[]>([])
  const [history, setHistory] = useState<Record<string, HealthPoint[]>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [output, setOutput] = useState<string | null>(null)
  const [outputError, setOutputError] = useState(false)
  const [logsFor, setLogsFor] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [connectInfo, setConnectInfo] = useState<CreateProjectResult | null>(null)
  const [backupsFor, setBackupsFor] = useState<string | null>(null)
  const [pbVersion, setPbVersion] = useState<PocketBaseVersionInfo | null>(null)
  const [pbUpgradeOpen, setPbUpgradeOpen] = useState(false)
  const [demo, setDemo] = useState(false)
  const [version, setVersion] = useState<VersionInfo | null>(null)
  const [auth, setAuth] = useState<'loading' | 'setup' | 'login' | 'ready'>('loading')
  const [errorHint, setErrorHint] = useState<string | null>(null)
  const [lastChecked, setLastChecked] = useState<string | null>(null)
  const [updating, setUpdating] = useState(false)
  const [updateMsg, setUpdateMsg] = useState<string | null>(null)
  const [updateError, setUpdateError] = useState<string | null>(null)
  const outputRef = useRef<HTMLDivElement | null>(null)
  const updateTimer = useRef<ReturnType<typeof setInterval> | null>(null)

  const load = async () => {
    try {
      setError(null)
      setErrorHint(null)
      const data = await fetchInstances()
      setInstances(data)
      const checked = data
        .map((i) => i.health?.checked_at)
        .filter(Boolean)
        .sort()
        .pop()
      if (checked) setLastChecked(checked)
      // fetch history per instance (best-effort, ignore failures)
      const h: Record<string, HealthPoint[]> = {}
      await Promise.all(
        data.map(async (i) => {
          try {
            h[i.name] = await fetchHistory(i.name)
          } catch {
            /* ignore */
          }
        }),
      )
      setHistory(h)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'failed to load')
      setErrorHint((e as { hint?: string }).hint ?? null)
    }
  }

  const loadVersion = () => fetchVersion().then(setVersion).catch(() => {})
  const loadSettings = () => fetchSettings().then((s) => setDemo(!!s.demo)).catch(() => {})
  const loadPBVersion = () => fetchPocketBaseVersion().then(setPbVersion).catch(() => {})

  // One-click update: ask the server to run update.sh, then wait for Locket to
  // come back with a new version and reload the page.
  const onUpdate = async () => {
    if (!version || updating) return
    const from = version.version
    setUpdating(true)
    setUpdateError(null)
    setUpdateMsg('Starting update…')
    try {
      await startUpdate()
      setUpdateMsg('Updating — Locket is restarting, this page reloads when the new version is up…')
      const started = Date.now()
      updateTimer.current = setInterval(async () => {
        try {
          const health = await fetch('/api/health')
          if (health.ok) {
            const v = await fetchVersion()
            if (v.version !== from) {
              if (updateTimer.current) clearInterval(updateTimer.current)
              window.location.reload()
              return
            }
          }
        } catch {
          /* server is restarting — keep waiting */
        }
        if (Date.now() - started > 180000) {
          if (updateTimer.current) clearInterval(updateTimer.current)
          setUpdating(false)
          setUpdateMsg(null)
          setUpdateError('Update is taking longer than expected — check `journalctl -u locket` or the update log on the server.')
        }
      }, 2500)
    } catch (e) {
      setUpdating(false)
      setUpdateMsg(null)
      setUpdateError(e instanceof Error ? e.message : 'failed to start update')
    }
  }

  useEffect(() => {
    ;(async () => {
      try {
        const status = await fetchAuthStatus()
        if (status.setup_required) {
          setAuth('setup')
        } else if (status.authenticated) {
          setAuth('ready')
          await load()
          loadVersion()
          loadSettings()
          loadPBVersion()
        } else {
          setAuth('login')
        }
      } catch {
        setAuth('login')
      }
    })()
  }, [])

  // Refresh health while the tab is visible so the dashboard stays live
  // without clicking Refresh.
  useEffect(() => {
    if (auth !== 'ready') return
    const id = setInterval(() => {
      if (document.visibilityState === 'visible') void load()
    }, 20000)
    return () => clearInterval(id)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [auth])

  // Keep the latest action output in view when it appears.
  useEffect(() => {
    if (output !== null) outputRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
  }, [output])

  // Stop the update watcher if the component goes away.
  useEffect(() => {
    return () => {
      if (updateTimer.current) clearInterval(updateTimer.current)
    }
  }, [])

  const onAuthed = async (key: string) => {
    storeKey(key)
    setAuth('ready')
    await load()
    loadVersion()
    loadSettings()
    loadPBVersion()
  }

  const logout = () => {
    clearStoredKey()
    setAuth('login')
    setInstances([])
    setVersion(null)
  }

  const act = async (name: string, action: 'deploy' | 'restart') => {
    // Clear any previous output so a new action starts clean (previously a
    // stale error stayed on screen until the page was refreshed).
    setBusy(`${name}:${action}`)
    setOutput(null)
    setOutputError(false)
    try {
      setOutput(await runAction(name, action))
      await load()
    } catch (e) {
      const err = e as Error & { output?: string }
      setOutput(err.output ? `${err.message}\n\n${err.output}` : (e instanceof Error ? e.message : 'action failed'))
      setOutputError(true)
    } finally {
      setBusy(null)
    }
  }

  // suggest the next free port (max used + 1), starting at 8091
  const nextPort = () => {
    const used = instances
      .map((i) => Number(i.port))
      .filter((n) => !Number.isNaN(n))
    const max = used.length ? Math.max(...used) : 8090
    return String(max + 1)
  }

  const onProjectCreated = (result: CreateProjectResult) => {
    if (result.output) setOutput(result.output)
    setOutputError(false)
    setConnectInfo(result)
    void load()
  }

  return (
    <div className="min-h-screen">
      {auth === 'setup' && <AuthGate mode="setup" onAuthed={onAuthed} />}
      {auth === 'login' && <AuthGate mode="login" onAuthed={onAuthed} />}
      {auth === 'ready' && (
        <>
      <header className="border-b border-slate-200 bg-white">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-4">
          <h1 className="flex items-center gap-2 text-lg font-semibold tracking-tight">
            <img src={locketIcon} alt="" className="h-6 w-6" />
            <span>
              Locket
              <span className="ml-2 text-sm font-normal text-slate-400">
                PocketBase fleet{lastChecked ? ` · checked ${fmtClock(lastChecked)}` : ''}
              </span>
            </span>
            {version && (
              <span className="ml-2 rounded-full bg-slate-100 px-2 py-0.5 text-xs text-slate-500">
                v{version.version.replace(/^v/, '')}
              </span>
            )}
            {demo && (
              <span className="ml-2 rounded-full bg-amber-100 px-2 py-0.5 text-xs text-amber-700">
                demo — sample data
              </span>
            )}
          </h1>
          <div className="flex items-center gap-2">
            <a
              href="https://atensaiadmin.github.io/locket/"
              target="_blank"
              rel="noreferrer"
              className="px-2 py-1.5 text-sm font-medium text-slate-600 hover:text-slate-900"
            >
              Docs
            </a>
            <Button
              onClick={() => setCreating(true)}
              disabled={!!busy || demo}
              title={demo ? 'Disabled in demo mode' : undefined}
            >
              ＋ New Project
            </Button>
            <Button variant="ghost" onClick={load} disabled={!!busy}>
              ↻ Refresh
            </Button>
            <Button variant="ghost" onClick={() => setSettingsOpen(true)}>
              Settings
            </Button>
            <Button variant="ghost" onClick={logout}>
              Log out
            </Button>
          </div>
        </div>
        {version?.update_available && (
          <div className="border-t border-amber-200 bg-amber-50 px-6 py-2 text-sm text-amber-800">
            <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-3 gap-y-1">
              <span>
                ✨ New version available: <strong>v{version.latest.replace(/^v/, '')}</strong> (you're
                on v{version.version.replace(/^v/, '')}).
              </span>
              <button
                onClick={onUpdate}
                disabled={updating}
                className="rounded-md border border-amber-300 bg-amber-100 px-2.5 py-1 text-xs font-semibold text-amber-900 transition-colors hover:bg-amber-200 disabled:opacity-60"
              >
                {updating ? 'Updating…' : 'Update now'}
              </button>
              <a
                href={`https://github.com/${'atensaiadmin'}/locket/releases`}
                target="_blank"
                rel="noreferrer"
                className="text-xs font-medium underline underline-offset-2 hover:text-amber-900"
              >
                View releases
              </a>
              {updateMsg && <span className="text-xs text-amber-700">{updateMsg}</span>}
              {updateError && <span className="text-xs text-rose-700">{updateError}</span>}
            </div>
          </div>
        )}
        {pbVersion?.update_available && (
          <div className="border-t border-sky-200 bg-sky-50 px-6 py-2 text-sm text-sky-900">
            <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-3 gap-y-1">
              <span>
                ⬆ PocketBase <strong>v{pbVersion.latest}</strong> is available — your instances run v
                {pbVersion.installed}.
              </span>
              <button
                onClick={() => setPbUpgradeOpen(true)}
                className="rounded-md border border-sky-300 bg-sky-100 px-2.5 py-1 text-xs font-semibold text-sky-900 transition-colors hover:bg-sky-200"
              >
                Upgrade…
              </button>
              <a
                href="https://github.com/pocketbase/pocketbase/releases"
                target="_blank"
                rel="noreferrer"
                className="text-xs font-medium underline underline-offset-2 hover:text-sky-950"
              >
                Release notes
              </a>
            </div>
          </div>
        )}
      </header>

      <main className="mx-auto max-w-6xl px-6 py-8">
        {connectInfo && (
          <ConnectCard result={connectInfo} onDismiss={() => setConnectInfo(null)} />
        )}

        {error && (
          <div className="mb-4 rounded-lg border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">
            <p className="font-semibold">Couldn't load your instances</p>
            <p className="mt-1 break-words">{error}</p>
            {errorHint && <p className="mt-2 text-rose-600">{errorHint}</p>}
          </div>
        )}

        {instances.length === 0 && !error ? (
          <div className="rounded-xl border border-dashed border-slate-300 bg-white px-6 py-12 text-center">
            <p className="text-sm font-semibold text-slate-700">No instances found in projects.conf</p>
            <p className="mx-auto mt-1 max-w-lg text-sm text-slate-500">
              Locket lists the PocketBase instances from your{' '}
              <code className="rounded bg-slate-100 px-1">projects.conf</code> — one line per instance:
            </p>
            <pre className="mx-auto mt-3 inline-block rounded-lg bg-slate-900 px-4 py-2 text-left text-xs text-slate-100">
              myapp 8091 myapp.example.com
            </pre>
            <p className="mt-3 text-sm text-slate-500">
              Add one below, or edit projects.conf on the server (the domain is optional) and click
              Refresh.
            </p>
            <div className="mt-4 flex flex-wrap items-center justify-center gap-3">
              <Button onClick={() => setCreating(true)}>＋ New Project</Button>
              <a
                href="https://atensaiadmin.github.io/locket/quickstart/"
                target="_blank"
                rel="noreferrer"
                className="text-sm font-medium text-slate-600 underline underline-offset-2 hover:text-slate-900"
              >
                Quick start guide →
              </a>
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
            {instances.map((i) => {
              const cardBusy = busy?.startsWith(`${i.name}:`) ?? false
              return (
              <article
                key={i.name}
                className="flex flex-col rounded-xl border border-slate-200 bg-white shadow-sm transition-shadow hover:shadow-md"
              >
                <div className="flex items-start justify-between gap-3 px-5 pt-5">
                  <div className="min-w-0">
                    <h3 className="truncate text-sm font-semibold text-slate-900">{i.name}</h3>
                    <p className="mt-0.5 truncate text-xs text-slate-500">
                      {i.domain ? (
                        <a
                          href={`https://${i.domain}/_/`}
                          target="_blank"
                          rel="noreferrer"
                          className="underline decoration-slate-300 hover:text-slate-900"
                        >
                          {i.domain}
                        </a>
                      ) : (
                        <span className="text-slate-400">no domain</span>
                      )}
                      <span className="mx-1.5 text-slate-300">•</span>
                      Port {i.port}
                    </p>
                    {!i.health.healthy && i.health.message && (
                      <p className="mt-0.5 truncate text-xs text-rose-500" title={i.health.message}>
                        {shortReason(i.health.message)}
                      </p>
                    )}
                  </div>
                  <StatusDot healthy={i.health.healthy} message={i.health.message} />
                </div>

                <div className="mt-4 border-y border-slate-100 bg-slate-50/60 px-5 py-3">
                  <div className="grid grid-cols-2 gap-x-4 gap-y-3 text-xs">
                    <div>
                      <p className="text-slate-400">Uptime</p>
                      <p className="mt-0.5 font-medium text-slate-700">
                        {fmtUptime(i.ops?.uptime_seconds ?? 0)}
                      </p>
                    </div>
                    <div>
                      <p className="text-slate-400">Disk</p>
                      <p className="mt-0.5 font-medium text-slate-700">
                        {i.ops?.disk_available ? fmtBytes(i.ops.disk_bytes) : '–'}
                      </p>
                    </div>
                    <div>
                      <p className="text-slate-400">Backups</p>
                      <p className="mt-0.5 font-medium text-slate-700">
                        {i.ops?.backup_count ? `${i.ops.backup_count}` : '–'}
                      </p>
                    </div>
                    <div>
                      <p className="text-slate-400">PB</p>
                      <p className="mt-0.5 font-medium text-slate-700">
                        {i.ops?.version ? `v${i.ops.version.replace(/^v/, '')}` : '–'}
                      </p>
                    </div>
                  </div>
                  <div className="mt-3 flex items-center justify-between border-t border-slate-100 pt-3 text-xs">
                    <p className="text-slate-400">History</p>
                    <Sparkline points={history[i.name] ?? []} />
                  </div>
                </div>

                <div className="mt-auto flex items-center gap-2 px-5 py-4">
                  <Button variant="outline" onClick={() => setLogsFor(i.name)}>
                    Logs
                  </Button>
                  <Button variant="outline" onClick={() => setBackupsFor(i.name)}>
                    Backups
                  </Button>
                  <Button
                    variant="outline"
                    disabled={cardBusy}
                    onClick={() => act(i.name, 'restart')}
                  >
                    {busy === `${i.name}:restart` ? 'Restarting…' : 'Restart'}
                  </Button>
                  <Button
                    variant="outline"
                    className="ml-auto"
                    disabled={cardBusy}
                    onClick={() => act(i.name, 'deploy')}
                  >
                    {busy === `${i.name}:deploy` ? 'Deploying…' : 'Deploy'}
                  </Button>
                </div>
              </article>
              )
            })}
          </div>
        )}

        {output !== null && (
          <div
            ref={outputRef}
            className={`mt-4 overflow-hidden rounded-lg border bg-slate-900 text-xs text-slate-100 ${
              outputError ? 'border-rose-500/50' : 'border-slate-200'
            }`}
          >
            <div className="flex items-center justify-between border-b border-slate-700/50 px-4 py-2">
              <span
                className={`text-[10px] font-semibold uppercase tracking-wider ${
                  outputError ? 'text-rose-400' : 'text-slate-400'
                }`}
              >
                {outputError ? '✕ Action failed' : 'Output'}
              </span>
              <button
                onClick={() => {
                  setOutput(null)
                  setOutputError(false)
                }}
                aria-label="Dismiss output"
                className="rounded px-1.5 text-sm leading-none text-slate-400 hover:bg-slate-700/50 hover:text-slate-100"
              >
                ✕
              </button>
            </div>
            <pre className="max-h-96 overflow-auto whitespace-pre-wrap p-4">{output}</pre>
          </div>
        )}
      </main>

      {logsFor && <LogsDrawer name={logsFor} onClose={() => setLogsFor(null)} />}
      {pbUpgradeOpen && pbVersion && (
        <PocketBaseUpgradeModal
          info={pbVersion}
          instances={instances.map((i) => ({ name: i.name, port: i.port }))}
          onClose={() => setPbUpgradeOpen(false)}
          onDone={() => {
            loadPBVersion()
            void load()
          }}
        />
      )}
      {backupsFor && (
        <BackupsModal
          name={backupsFor}
          demo={demo}
          onClose={() => setBackupsFor(null)}
          onChanged={() => void load()}
        />
      )}
      {creating && (
        <NewProjectModal
          defaultPort={nextPort()}
          onClose={() => setCreating(false)}
          onCreated={onProjectCreated}
        />
      )}
      {settingsOpen && <SettingsModal onClose={() => setSettingsOpen(false)} />}
        </>
      )}
    </div>
  )
}
