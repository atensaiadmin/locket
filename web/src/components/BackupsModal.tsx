import { useCallback, useEffect, useState } from 'react'
import {
  createBackup,
  downloadBackup,
  fetchBackups,
  restoreBackup,
  setBackupSchedule,
  type Backup,
  type BackupsInfo,
} from '../api'
import { Button } from './Button'

interface BackupsModalProps {
  name: string
  demo?: boolean
  onClose: () => void
  /** Called after a restore changed the instance's data (refresh health/ops). */
  onChanged: () => void
}

const PRESETS = [
  { label: 'Off', cron: '' },
  { label: 'Hourly', cron: '0 * * * *' },
  { label: 'Every 6h', cron: '0 */6 * * *' },
  { label: 'Daily 03:00', cron: '0 3 * * *' },
  { label: 'Weekly', cron: '0 3 * * 0' },
]

function fmtSize(n: number): string {
  if (!n) return '–'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MB`
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

function fmtWhen(iso: string): string {
  const t = new Date(iso).getTime()
  if (!t) return iso
  const secs = Math.max(0, Math.round((Date.now() - t) / 1000))
  if (secs < 60) return 'just now'
  if (secs < 3600) return `${Math.round(secs / 60)} min ago`
  if (secs < 86400) return `${Math.round(secs / 3600)} h ago`
  if (secs < 86400 * 30) return `${Math.round(secs / 86400)} d ago`
  return new Date(iso).toLocaleDateString()
}

export function BackupsModal({ name, demo = false, onClose, onChanged }: BackupsModalProps) {
  const [info, setInfo] = useState<BackupsInfo | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [result, setResult] = useState<{ ok: boolean; output: string } | null>(null)
  const [confirmKey, setConfirmKey] = useState<string | null>(null)
  const [cron, setCron] = useState('')
  const [keep, setKeep] = useState('3')

  const load = useCallback(async () => {
    try {
      setLoadError(null)
      const data = await fetchBackups(name)
      setInfo(data)
      setCron(data.schedule?.cron ?? '')
      setKeep(String(data.schedule?.cronMaxKeep ?? 3))
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : 'failed to load backups')
    } finally {
      setLoading(false)
    }
  }, [name])

  useEffect(() => {
    setLoading(true)
    void load()
  }, [load])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  const doCreate = async () => {
    setBusy('create')
    setError(null)
    setNotice(null)
    setResult(null)
    try {
      const r = await createBackup(name)
      setNotice(r.output)
      await load()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'backup failed')
    } finally {
      setBusy(null)
    }
  }

  const doDownload = async (b: Backup) => {
    setBusy(`download:${b.key}`)
    setError(null)
    try {
      await downloadBackup(name, b.key)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'download failed')
    } finally {
      setBusy(null)
    }
  }

  const doRestore = async (key: string) => {
    setBusy(`restore:${key}`)
    setError(null)
    setNotice(null)
    setResult(null)
    try {
      const out = await restoreBackup(name, key)
      setResult({ ok: true, output: out })
      setConfirmKey(null)
      onChanged()
      await load()
    } catch (e) {
      const err = e as Error & { output?: string }
      setError(err.message)
      if (err.output) setResult({ ok: false, output: err.output })
      onChanged()
    } finally {
      setBusy(null)
    }
  }

  const doSaveSchedule = async () => {
    setBusy('schedule')
    setError(null)
    setNotice(null)
    try {
      const r = await setBackupSchedule(name, cron.trim(), Number(keep) || 0)
      setNotice(r.message)
      await load()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'could not save the schedule')
    } finally {
      setBusy(null)
    }
  }

  const dirty =
    !!info &&
    (cron.trim() !== (info.schedule?.cron ?? '') ||
      (Number(keep) || 0) !== (info.schedule?.cronMaxKeep ?? 3))

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={`Backups — ${name}`}
        onClick={(e) => e.stopPropagation()}
        className="flex max-h-[88vh] w-full max-w-2xl flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-2xl"
      >
        <div className="flex items-center justify-between border-b border-slate-200 px-4 py-3">
          <h2 className="text-sm font-semibold">
            Backups — <span className="font-mono">{name}</span>
          </h2>
          <button
            onClick={onClose}
            className="rounded px-2 py-1 text-slate-500 hover:bg-slate-100"
            aria-label="Close backups"
          >
            ✕
          </button>
        </div>

        <div className="flex flex-col gap-5 overflow-auto p-4 text-sm">
          {demo && (
            <p className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800">
              Demo mode — sample data. Real backups, schedules and restores are disabled here.
            </p>
          )}

          {loading && <p className="text-xs text-slate-500">Loading backups…</p>}

          {loadError && (
            <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-700">
              {loadError}
            </div>
          )}

          {info && !info.available && (
            <div className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-800">
              {info.message || 'Backups are not available for this instance right now.'}
            </div>
          )}

          {info?.available && (
            <>
              {/* Backup now */}
              <section>
                <div className="flex flex-wrap items-center gap-3">
                  <Button onClick={doCreate} disabled={demo || busy !== null}>
                    {busy === 'create' ? 'Backing up…' : 'Backup now'}
                  </Button>
                  <p className="text-xs text-slate-500">
                    PocketBase's own backup system writes a consistent snapshot zip
                    {info.dir ? (
                      <>
                        {' '}
                        to <code className="rounded bg-slate-100 px-1">{info.dir}</code>
                      </>
                    ) : null}{' '}
                    — Locket never tars a live <code className="rounded bg-slate-100 px-1">data.db</code>.
                  </p>
                </div>
              </section>

              {/* Schedule */}
              <section>
                <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">
                  Scheduled backups
                </h3>
                <p className="mt-1 text-xs text-slate-500">
                  Saved into PocketBase's own backups settings (cron + retention) — PocketBase runs
                  the schedule itself, no external cron needed.
                </p>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {PRESETS.map((p) => (
                    <button
                      key={p.label}
                      type="button"
                      onClick={() => setCron(p.cron)}
                      disabled={demo}
                      className={`rounded-full border px-2.5 py-1 text-xs font-medium transition-colors disabled:opacity-50 ${
                        cron.trim() === p.cron
                          ? 'border-slate-900 bg-slate-900 text-white'
                          : 'border-slate-200 bg-white text-slate-600 hover:border-slate-300'
                      }`}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
                <div className="mt-2 grid grid-cols-[1fr_140px] gap-3">
                  <label className="block">
                    <span className="mb-1 block text-xs text-slate-500">
                      Cron (minute hour day month weekday)
                    </span>
                    <input
                      value={cron}
                      onChange={(e) => setCron(e.target.value)}
                      placeholder="0 3 * * *  (empty = off)"
                      disabled={demo}
                      className="w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-sm focus:border-slate-500 focus:outline-none disabled:bg-slate-50"
                    />
                  </label>
                  <label className="block">
                    <span className="mb-1 block text-xs text-slate-500">Keep last</span>
                    <input
                      type="number"
                      min={0}
                      value={keep}
                      onChange={(e) => setKeep(e.target.value)}
                      disabled={demo}
                      className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none disabled:bg-slate-50"
                    />
                  </label>
                </div>
                <div className="mt-2 flex items-center gap-3">
                  <Button
                    variant="outline"
                    onClick={doSaveSchedule}
                    disabled={demo || busy !== null || !dirty}
                  >
                    {busy === 'schedule' ? 'Saving…' : 'Save schedule'}
                  </Button>
                  <span className="text-xs text-slate-500">
                    Currently:{' '}
                    {info.schedule?.cron ? (
                      <>
                        cron <code className="rounded bg-slate-100 px-1">{info.schedule.cron}</code>, keep{' '}
                        {info.schedule.cronMaxKeep === 0 ? 'all' : info.schedule.cronMaxKeep}
                      </>
                    ) : (
                      'off'
                    )}
                    {' '}· keep last 0 = keep all
                  </span>
                </div>
              </section>

              {/* List */}
              <section>
                <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">
                  Backups ({info.backups.length})
                </h3>
                {info.backups.length === 0 ? (
                  <p className="mt-2 rounded-lg border border-dashed border-slate-200 px-3 py-4 text-center text-xs text-slate-500">
                    No backups yet — click <em>Backup now</em> to create the first one.
                  </p>
                ) : (
                  <ul className="mt-2 divide-y divide-slate-100 rounded-lg border border-slate-200">
                    {info.backups.map((b) => (
                      <li key={b.key} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2">
                        <div className="min-w-0 flex-1">
                          <p className="truncate font-mono text-xs text-slate-800">{b.key}</p>
                          <p className="text-xs text-slate-400">
                            {fmtSize(b.size)} · {fmtWhen(b.modified)}
                          </p>
                        </div>
                        <Button
                          variant="ghost"
                          className="!px-2 !py-1 !text-xs"
                          onClick={() => doDownload(b)}
                          disabled={demo || busy !== null}
                        >
                          {busy === `download:${b.key}` ? 'Downloading…' : 'Download'}
                        </Button>
                        <Button
                          variant="outline"
                          className="!px-2 !py-1 !text-xs"
                          onClick={() => setConfirmKey(confirmKey === b.key ? null : b.key)}
                          disabled={demo || busy !== null}
                        >
                          {busy === `restore:${b.key}` ? 'Restoring…' : 'Restore'}
                        </Button>
                      </li>
                    ))}
                  </ul>
                )}

                {confirmKey && (
                  <div className="mt-3 rounded-lg border border-rose-200 bg-rose-50 px-3 py-3 text-xs text-rose-800">
                    <p className="font-semibold">Restore {confirmKey}?</p>
                    <p className="mt-1 leading-relaxed">
                      This <strong>replaces all current data</strong> in <span className="font-mono">{name}</span>{' '}
                      with the backup's contents. Locket first takes a safety backup of the current
                      state, stops the instance while it swaps the database files, clears stale
                      SQLite WAL files, then starts it and waits for a healthy check — rolling back
                      automatically if it does not come up.
                    </p>
                    <div className="mt-2 flex gap-2">
                      <Button
                        className="!bg-rose-600 !px-2.5 !py-1 !text-xs hover:!bg-rose-700"
                        onClick={() => doRestore(confirmKey)}
                        disabled={busy !== null}
                      >
                        {busy === `restore:${confirmKey}` ? 'Restoring…' : 'Yes, restore this backup'}
                      </Button>
                      <Button
                        variant="ghost"
                        className="!px-2.5 !py-1 !text-xs"
                        onClick={() => setConfirmKey(null)}
                        disabled={busy !== null}
                      >
                        Cancel
                      </Button>
                    </div>
                  </div>
                )}
              </section>

              {notice && (
                <p className="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
                  ✓ {notice}
                </p>
              )}
              {error && (
                <p className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700">
                  ✕ {error}
                </p>
              )}
              {result && (
                <div
                  className={`overflow-hidden rounded-lg border bg-slate-900 text-xs text-slate-100 ${
                    result.ok ? 'border-slate-700' : 'border-rose-500/50'
                  }`}
                >
                  <div className="border-b border-slate-700/50 px-3 py-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                    {result.ok ? 'Restore log' : 'Restore failed'}
                  </div>
                  <pre className="max-h-56 overflow-auto whitespace-pre-wrap p-3">{result.output}</pre>
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  )
}
