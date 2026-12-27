import { useEffect, useRef, useState } from 'react'
import {
  createProject,
  dnsCheck,
  fetchSchemas,
  suggestPort,
  type CreateProjectResult,
  type DNSCheckResult,
  type SchemaTemplate,
} from '../api'
import { Button } from './Button'

interface NewProjectModalProps {
  defaultPort: string
  onClose: () => void
  onCreated: (result: CreateProjectResult) => void
}

export function NewProjectModal({ defaultPort, onClose, onCreated }: NewProjectModalProps) {
  const [name, setName] = useState('')
  const [port, setPort] = useState(defaultPort)
  const [domain, setDomain] = useState('')
  const [suEmail, setSuEmail] = useState('')
  const [starters, setStarters] = useState<SchemaTemplate[]>([])
  const [starter, setStarter] = useState('blank')
  const [suPassword, setSuPassword] = useState('')
  const [dns, setDns] = useState<DNSCheckResult | null>(null)
  const [dnsBusy, setDnsBusy] = useState(false)
  const [dnsError, setDnsError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [output, setOutput] = useState<string | null>(null)
  const portTouched = useRef(false)

  // Starter schema blueprints come from the server (embedded in the binary,
  // plus any custom folders an admin added to <pbhome>/schema-templates).
  useEffect(() => {
    let alive = true
    fetchSchemas()
      .then((list) => {
        if (alive) setStarters(list)
      })
      .catch(() => {
        /* starter picker falls back to Blank only */
      })
    return () => {
      alive = false
    }
  }, [])

  // Ask the server for the first actually-free port (the client-side max+1
  // guess can collide with something else listening on the box).
  useEffect(() => {
    let alive = true
    suggestPort()
      .then((p) => {
        if (alive && !portTouched.current) setPort(p)
      })
      .catch(() => {
        /* keep the client-side suggestion */
      })
    return () => {
      alive = false
    }
  }, [])

  const checkDns = async () => {
    const d = domain.trim().toLowerCase()
    if (!d) return
    setDnsBusy(true)
    setDnsError(null)
    setDns(null)
    try {
      setDns(await dnsCheck(d))
    } catch (e) {
      setDnsError(e instanceof Error ? e.message : 'DNS check failed')
    } finally {
      setDnsBusy(false)
    }
  }

  const suInvalid = !!suPassword && !suEmail.trim()
  const canSubmit = name.trim() && port.trim() && !suInvalid && !busy

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    setOutput(null)
    try {
      const res = await createProject(
        name.trim(),
        port.trim(),
        domain.trim(),
        suEmail.trim().toLowerCase(),
        suPassword,
        starter === 'blank' ? '' : starter,
      )
      // Success: the connect card + provisioning output are shown by the App,
      // and the modal closes — otherwise the form stays open with the "Create
      // project" button still active, and re-clicking errors with "project
      // already exists".
      onCreated(res)
      onClose()
    } catch (e) {
      const msg = e instanceof Error ? e.message : 'failed to create project'
      setError(msg)
      const out = (e as { output?: string }).output
      if (out) setOutput(out) // show the script's own output so failures are diagnosable
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4">
      <div className="flex max-h-[92vh] w-full max-w-xl flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-2xl">
        <div className="flex items-center justify-between border-b border-slate-200 px-4 py-3">
          <h2 className="text-sm font-semibold">New Project</h2>
          <button
            onClick={onClose}
            className="rounded px-2 py-1 text-slate-500 hover:bg-slate-100"
            aria-label="Close"
          >
            ✕
          </button>
        </div>

        <form onSubmit={submit} className="flex flex-col gap-4 overflow-y-auto p-4">
          <label className="block text-sm">
            <span className="mb-1 block text-slate-500">Name</span>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. idea1"
              autoFocus
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
            />
            <span className="mt-1 block text-xs text-slate-400">
              2-63 chars, lowercase letters / digits / hyphens
            </span>
          </label>

          <div className="grid grid-cols-2 gap-4">
            <label className="block text-sm">
              <span className="mb-1 block text-slate-500">Port</span>
              <input
                value={port}
                onChange={(e) => {
                  portTouched.current = true
                  setPort(e.target.value)
                }}
                placeholder="8091"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
              />
              <span className="mt-1 block text-xs text-slate-400">1024-65535, must be free</span>
            </label>

            <label className="block text-sm">
              <div className="mb-1 flex items-center justify-between">
                <span className="text-slate-500">Domain (optional)</span>
                <button
                  type="button"
                  onClick={checkDns}
                  disabled={!domain.trim() || dnsBusy}
                  className="text-xs font-medium text-slate-500 underline underline-offset-2 hover:text-slate-900 disabled:text-slate-300 disabled:no-underline"
                >
                  {dnsBusy ? 'Checking…' : 'Check DNS'}
                </button>
              </div>
              <input
                value={domain}
                onChange={(e) => {
                  setDomain(e.target.value)
                  setDns(null)
                  setDnsError(null)
                }}
                placeholder="idea1.example.com"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
              />
              <span className="mt-1 block text-xs text-slate-400">
                Leave blank to serve on the port only — point DNS here after creating
              </span>
            </label>
          </div>

          {dns && (
            <div
              className={`rounded-lg border px-3 py-2 text-xs ${
                dns.matches_server
                  ? 'border-emerald-200 bg-emerald-50 text-emerald-800'
                  : dns.resolves
                    ? 'border-amber-200 bg-amber-50 text-amber-800'
                    : 'border-slate-200 bg-slate-50 text-slate-600'
              }`}
            >
              {dns.matches_server ? (
                <>
                  ✓ <strong>{dns.domain}</strong> points to this server ({dns.server_ip}).
                </>
              ) : dns.resolves ? (
                <>
                  ⚠ <strong>{dns.domain}</strong> resolves to {dns.addresses.join(', ')}, but this
                  server is {dns.server_ip || 'unknown'}. Update the A record or requests will never
                  reach your server — you can still create the project and fix DNS later.
                </>
              ) : (
                <>
                  ✕ <strong>{dns.domain}</strong> doesn't resolve yet
                  {dns.error ? ` (${dns.error})` : ''}. Create an A record pointing to{' '}
                  {dns.server_ip || 'this server'} — you can still create the project and fix DNS
                  later.
                </>
              )}
            </div>
          )}

          {dnsError && (
            <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-700">
              DNS check failed: {dnsError}
            </div>
          )}

          <fieldset className="rounded-lg border border-slate-200 p-3">
            <legend className="px-1 text-xs font-semibold uppercase tracking-wide text-slate-400">
              Starter schema
            </legend>
            <p className="mb-2 text-xs text-slate-500">
              Starter collections shipped as plain{' '}
              <code className="rounded bg-slate-100 px-1">pb_migrations</code> — PocketBase creates
              them itself on first start, so you can edit or drop them later.
            </p>
            <div className="grid grid-cols-2 gap-2">
              {[{ id: 'blank', title: 'Blank', description: 'No collections — design your own schema in the admin UI.', collections: [] as string[] }, ...starters].map((t) => {
                const active = starter === t.id
                return (
                  <label
                    key={t.id}
                    className={`flex cursor-pointer flex-col gap-0.5 rounded-lg border px-2.5 py-2 transition-colors ${
                      active
                        ? 'border-slate-900 bg-slate-50 ring-1 ring-slate-900'
                        : 'border-slate-200 hover:border-slate-300'
                    }`}
                  >
                    <input
                      type="radio"
                      name="starter"
                      className="sr-only"
                      checked={active}
                      onChange={() => setStarter(t.id)}
                    />
                    <span className="flex items-center gap-1.5 text-xs font-semibold text-slate-800">
                      <span
                        className={`inline-block h-2 w-2 rounded-full ${active ? 'bg-slate-900' : 'border border-slate-300'}`}
                      />
                      {t.title}
                    </span>
                    <span className="text-[11px] leading-snug text-slate-500">{t.description}</span>
                    {t.collections.length > 0 && (
                      <span className="mt-0.5 flex flex-wrap gap-1">
                        {t.collections.map((c) => (
                          <code key={c} className="rounded bg-slate-100 px-1 text-[10px] text-slate-600">
                            {c}
                          </code>
                        ))}
                      </span>
                    )}
                  </label>
                )
              })}
            </div>
          </fieldset>

          <fieldset className="rounded-lg border border-slate-200 p-3">
            <legend className="px-1 text-xs font-semibold uppercase tracking-wide text-slate-400">
              Superuser (optional)
            </legend>
            <p className="mb-2 text-xs text-slate-500">
              Creates the PocketBase admin with the official{' '}
              <code className="rounded bg-slate-100 px-1">pocketbase superuser upsert</code> CLI so{' '}
              <code className="rounded bg-slate-100 px-1">/_/</code> is ready to sign in to. Leave
              both blank to create it yourself later.
            </p>
            <div className="grid grid-cols-2 gap-4">
              <label className="block text-sm">
                <span className="mb-1 block text-slate-500">Email</span>
                <input
                  type="email"
                  value={suEmail}
                  onChange={(e) => setSuEmail(e.target.value)}
                  placeholder="you@example.com"
                  autoComplete="off"
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                />
              </label>
              <label className="block text-sm">
                <span className="mb-1 block text-slate-500">Password</span>
                <input
                  type="password"
                  value={suPassword}
                  onChange={(e) => setSuPassword(e.target.value)}
                  placeholder="leave blank to generate"
                  autoComplete="new-password"
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                />
              </label>
            </div>
            {suInvalid ? (
              <span className="mt-2 block text-xs text-rose-600">
                Enter a superuser email together with the password (or leave both blank).
              </span>
            ) : suEmail.trim() && !suPassword ? (
              <span className="mt-2 block text-xs text-slate-400">
                A strong password will be generated and shown once after creation.
              </span>
            ) : null}
          </fieldset>

          {error && (
            <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-700">
              {error}
            </div>
          )}

          {output && (
            <div className="rounded-lg border border-slate-200 bg-slate-900 p-3 text-xs text-slate-100">
              <pre className="max-h-40 overflow-auto whitespace-pre-wrap">{output}</pre>
            </div>
          )}

          <div className="flex justify-end gap-2 border-t border-slate-100 pt-3">
            <Button type="button" variant="ghost" onClick={onClose} disabled={busy}>
              Cancel
            </Button>
            <Button type="submit" disabled={!canSubmit}>
              {busy ? 'Creating…' : 'Create project'}
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}
