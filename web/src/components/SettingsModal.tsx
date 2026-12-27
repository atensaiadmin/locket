import { useEffect, useState } from 'react'
import { changeAccessKey, fetchSettings, storeKey, type SettingsInfo } from '../api'
import { Button } from './Button'

interface SettingsModalProps {
  onClose: () => void
}

const DOCS_URL = 'https://atensaiadmin.github.io/locket/'
const RELEASES_URL = 'https://github.com/atensaiadmin/locket/releases'
const REPO_URL = 'https://github.com/atensaiadmin/locket'

export function SettingsModal({ onClose }: SettingsModalProps) {
  const [info, setInfo] = useState<SettingsInfo | null>(null)
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState(false)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    fetchSettings()
      .then(setInfo)
      .catch(() => {
        /* the info section just stays empty */
      })
  }, [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  const changeKey = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    setDone(false)
    if (next.length < 8) {
      setError('New access key must be at least 8 characters')
      return
    }
    if (next !== confirm) {
      setError('New access keys do not match')
      return
    }
    setBusy(true)
    try {
      await changeAccessKey(current, next)
      storeKey(next) // keep this browser signed in with the new key
      setCurrent('')
      setNext('')
      setConfirm('')
      setDone(true)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'failed to change access key')
    } finally {
      setBusy(false)
    }
  }

  const updateCmd = info ? `bash ${info.install_dir}/scripts/update.sh` : ''
  const copyUpdate = async () => {
    if (!updateCmd) return
    try {
      await navigator.clipboard.writeText(updateCmd)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      /* ignore */
    }
  }

  const envManaged = info?.auth_source === 'env'

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Settings"
        onClick={(e) => e.stopPropagation()}
        className="flex max-h-[85vh] w-full max-w-lg flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-2xl"
      >
        <div className="flex items-center justify-between border-b border-slate-200 px-4 py-3">
          <h2 className="text-sm font-semibold">Settings</h2>
          <button
            onClick={onClose}
            className="rounded px-2 py-1 text-slate-500 hover:bg-slate-100"
            aria-label="Close settings"
          >
            ✕
          </button>
        </div>

        <div className="flex flex-col gap-5 overflow-auto p-4 text-sm">
          {info?.demo && (
            <p className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800">
              Demo mode — this dashboard serves sample data. No PocketBase instances are being
              managed and nothing on this machine is touched.
            </p>
          )}
          {/* Access key */}
          <section>
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">
              Access key
            </h3>
            {info?.demo ? (
              <p className="mt-2 text-xs text-slate-500">Access keys aren't used in demo mode.</p>
            ) : envManaged ? (
              <div className="mt-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs leading-relaxed text-amber-800">
                The access key is managed by the <code>LOCKET_TOKEN</code> environment variable in
                the systemd unit. To change it on the server:
                <pre className="mt-2 overflow-x-auto rounded bg-amber-100/70 px-2 py-1 text-[11px]">
                  sudo systemctl edit locket
                  # set Environment=LOCKET_TOKEN=your-new-key
                  sudo systemctl restart locket
                </pre>
              </div>
            ) : (
              <form onSubmit={changeKey} className="mt-2 flex flex-col gap-3">
                <label className="block">
                  <span className="mb-1 block text-slate-500">Current access key</span>
                  <input
                    type="password"
                    value={current}
                    onChange={(e) => setCurrent(e.target.value)}
                    autoComplete="current-password"
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                  />
                </label>
                <div className="grid grid-cols-2 gap-3">
                  <label className="block">
                    <span className="mb-1 block text-slate-500">New access key</span>
                    <input
                      type="password"
                      value={next}
                      onChange={(e) => setNext(e.target.value)}
                      autoComplete="new-password"
                      placeholder="At least 8 characters"
                      className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                    />
                  </label>
                  <label className="block">
                    <span className="mb-1 block text-slate-500">Confirm new key</span>
                    <input
                      type="password"
                      value={confirm}
                      onChange={(e) => setConfirm(e.target.value)}
                      autoComplete="new-password"
                      className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                    />
                  </label>
                </div>
                {error && <p className="text-xs text-rose-600">{error}</p>}
                {done && (
                  <p className="text-xs text-emerald-700">
                    Access key changed — this browser is already using the new key.
                  </p>
                )}
                <div className="flex justify-end">
                  <Button type="submit" disabled={busy || !current || !next || !confirm}>
                    {busy ? 'Changing…' : 'Change access key'}
                  </Button>
                </div>
              </form>
            )}
          </section>

          {/* Server info */}
          <section>
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">
              This server
            </h3>
            <dl className="mt-2 space-y-1.5 text-xs">
              <div className="flex gap-3">
                <dt className="w-28 shrink-0 text-slate-400">Version</dt>
                <dd className="font-mono text-slate-700">{info?.version ?? '–'}</dd>
              </div>
              <div className="flex gap-3">
                <dt className="w-28 shrink-0 text-slate-400">Config</dt>
                <dd className="break-all font-mono text-slate-700">{info?.config ?? '–'}</dd>
              </div>
              <div className="flex gap-3">
                <dt className="w-28 shrink-0 text-slate-400">PocketBase home</dt>
                <dd className="break-all font-mono text-slate-700">{info?.pbhome ?? '–'}</dd>
              </div>
              <div className="flex gap-3">
                <dt className="w-28 shrink-0 text-slate-400">Install dir</dt>
                <dd className="break-all font-mono text-slate-700">{info?.install_dir ?? '–'}</dd>
              </div>
            </dl>
          </section>

          {/* Update command */}
          <section>
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">
              Update from the terminal
            </h3>
            <div className="mt-2 flex items-center gap-2 rounded-lg bg-slate-900 px-3 py-2">
              <code className="flex-1 overflow-x-auto whitespace-nowrap text-xs text-slate-100">
                {updateCmd || 'bash /opt/locket/scripts/update.sh'}
              </code>
              <button
                onClick={copyUpdate}
                className="shrink-0 rounded border border-slate-600 px-2 py-0.5 text-xs text-slate-300 hover:bg-slate-700"
              >
                {copied ? 'Copied ✓' : 'Copy'}
              </button>
            </div>
            <p className="mt-1.5 text-xs text-slate-400">
              Same updater as the banner's <em>Update now</em>. It keeps your access key and
              config paths.
            </p>
          </section>

          {/* Links */}
          <section className="flex flex-wrap gap-x-4 gap-y-1 border-t border-slate-100 pt-3 text-xs font-medium">
            <a className="text-slate-600 underline underline-offset-2 hover:text-slate-900" href={DOCS_URL} target="_blank" rel="noreferrer">
              Documentation
            </a>
            <a className="text-slate-600 underline underline-offset-2 hover:text-slate-900" href={RELEASES_URL} target="_blank" rel="noreferrer">
              Releases
            </a>
            <a className="text-slate-600 underline underline-offset-2 hover:text-slate-900" href={REPO_URL} target="_blank" rel="noreferrer">
              GitHub
            </a>
          </section>
        </div>
      </div>
    </div>
  )
}
