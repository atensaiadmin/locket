import { useEffect, useRef, useState } from 'react'
import {
  fetchPocketBaseUpgrade,
  startPocketBaseUpgrade,
  type PBUpgradeJob,
  type PocketBaseVersionInfo,
} from '../api'
import { Button } from './Button'

interface PocketBaseUpgradeModalProps {
  info: PocketBaseVersionInfo
  instances: { name: string; port: string }[]
  onClose: () => void
  /** Called whenever the job finishes (refresh the fleet + version info). */
  onDone: () => void
}

export function PocketBaseUpgradeModal({ info, instances, onClose, onDone }: PocketBaseUpgradeModalProps) {
  const [job, setJob] = useState<PBUpgradeJob | null>(null)
  const [starting, setStarting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const logRef = useRef<HTMLPreElement | null>(null)
  const doneRef = useRef(false)

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  // Poll the job while it runs; refresh the dashboard once it finishes.
  useEffect(() => {
    if (!job || job.done) return
    const id = setInterval(async () => {
      try {
        const next = await fetchPocketBaseUpgrade()
        if (!next.running && next.done) {
          setJob(next)
          if (!doneRef.current) {
            doneRef.current = true
            onDone()
          }
        } else if (next.log) {
          setJob((prev) => ({ ...(prev ?? next), ...next }))
        }
      } catch {
        /* transient — keep polling */
      }
    }, 700)
    return () => clearInterval(id)
  }, [job, onDone])

  // Keep the newest log line in view.
  useEffect(() => {
    if (logRef.current) logRef.current.scrollTop = logRef.current.scrollHeight
  }, [job?.log?.length])

  const start = async () => {
    setStarting(true)
    setError(null)
    doneRef.current = false
    try {
      setJob(await startPocketBaseUpgrade(info.latest))
    } catch (e) {
      setError(e instanceof Error ? e.message : 'could not start the upgrade')
    } finally {
      setStarting(false)
    }
  }

  const canary = instances[0]?.name
  const rest = instances.slice(1)
  const running = !!job && job.running
  const done = !!job && job.done
  // keep the header stable while the job is shown (the parent refreshes `info` once the upgrade completes)
  const fromVersion = job ? job.from : info.installed
  const toVersion = job ? job.to : info.latest

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Upgrade PocketBase"
        onClick={(e) => e.stopPropagation()}
        className="flex max-h-[88vh] w-full max-w-2xl flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-2xl"
      >
        <div className="flex items-center justify-between border-b border-slate-200 px-4 py-3">
          <h2 className="text-sm font-semibold">
            Upgrade PocketBase{' '}
            <span className="font-mono text-slate-500">
              v{fromVersion} → v{toVersion}
            </span>
          </h2>
          <button
            onClick={onClose}
            className="rounded px-2 py-1 text-slate-500 hover:bg-slate-100"
            aria-label="Close upgrade dialog"
          >
            ✕
          </button>
        </div>

        <div className="flex flex-col gap-4 overflow-auto p-4 text-sm">
          {!job && (
            <>
              <p className="text-xs leading-relaxed text-slate-600">
                Locket upgrades the shared PocketBase binary for{' '}
                <strong>{instances.length} instance{instances.length === 1 ? '' : 's'}</strong> using
                the official PocketBase release from GitHub — never a patched build. Every instance
                is restarted briefly.
              </p>
              <ol className="space-y-1.5 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2.5 text-xs text-slate-700">
                <li>
                  <strong>1.</strong> Download the official PocketBase v{info.latest} release and
                  verify the binary (<code className="rounded bg-white px-1">--version</code>).
                </li>
                <li>
                  <strong>2.</strong> Take a <em>pre-upgrade backup</em> of every responding instance
                  via PocketBase's own backup API.
                </li>
                <li>
                  <strong>3.</strong> Stop all instances and swap the binary — the previous one is
                  kept as{' '}
                  <code className="rounded bg-white px-1">pocketbase.prev</code>.
                </li>
                <li>
                  <strong>4.</strong> <em>Canary:</em>{' '}
                  {canary ? (
                    <>
                      start <code className="rounded bg-white px-1">{canary}</code> first and wait
                      until it reports healthy.
                    </>
                  ) : (
                    <>no instances are configured, so the binary is simply upgraded.</>
                  )}
                </li>
                <li>
                  <strong>5.</strong>{' '}
                  {rest.length > 0 ? (
                    <>
                      Start the rest (<code className="rounded bg-white px-1">{rest.map((i) => i.name).join(', ')}</code>)
                      and wait until every instance is healthy.
                    </>
                  ) : (
                    <>Start any remaining instances and verify their health.</>
                  )}
                </li>
                <li>
                  <strong>6.</strong> If anything fails: put the previous binary back and restart
                  everything — <em>automatic rollback</em>.
                </li>
              </ol>
              {instances.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {instances.map((i) => (
                    <span
                      key={i.name}
                      className={`rounded-full px-2 py-0.5 text-xs ${
                        i.name === canary
                          ? 'bg-sky-100 font-medium text-sky-800'
                          : 'bg-slate-100 text-slate-600'
                      }`}
                    >
                      {i.name}
                      {i.name === canary ? ' · canary' : ''}
                    </span>
                  ))}
                </div>
              )}
              {error && (
                <p className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700">
                  ✕ {error}
                </p>
              )}
            </>
          )}

          {job && (
            <>
              <div
                className={`rounded-lg border px-3 py-2 text-xs ${
                  running
                    ? 'border-sky-200 bg-sky-50 text-sky-900'
                    : job.ok
                      ? 'border-emerald-200 bg-emerald-50 text-emerald-800'
                      : 'border-rose-200 bg-rose-50 text-rose-800'
                }`}
              >
                {running ? (
                  <>⏳ Upgrading PocketBase v{job.from} → v{job.to}… instances restart one by one.</>
                ) : job.ok ? (
                  <>✓ PocketBase upgraded to v{job.to} — every instance is healthy.</>
                ) : (
                  <>✕ {job.error}</>
                )}
              </div>
              <div className="overflow-hidden rounded-lg border border-slate-700 bg-slate-900 text-xs text-slate-100">
                <div className="border-b border-slate-700/50 px-3 py-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                  Upgrade log
                </div>
                <pre ref={logRef} className="max-h-72 overflow-auto whitespace-pre-wrap p-3">
                  {(job.log ?? []).join('\n')}
                </pre>
              </div>
              {running && (
                <p className="text-xs text-slate-500">
                  The upgrade runs on the server — closing this dialog won't stop it.
                </p>
              )}
            </>
          )}
        </div>

        <div className="flex justify-end gap-2 border-t border-slate-100 px-4 py-3">
          {!job ? (
            <>
              <Button variant="ghost" onClick={onClose} disabled={starting}>
                Cancel
              </Button>
              <Button onClick={start} disabled={starting}>
                {starting ? 'Starting…' : `Upgrade to v${info.latest}`}
              </Button>
            </>
          ) : done ? (
            <Button onClick={onClose}>Done</Button>
          ) : (
            <Button variant="ghost" onClick={onClose}>
              Hide
            </Button>
          )}
        </div>
      </div>
    </div>
  )
}
