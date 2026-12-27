import { useState } from 'react'
import type { CreateProjectResult } from '../api'
import { Button } from './Button'

interface ConnectCardProps {
  result: CreateProjectResult
  onDismiss: () => void
}

async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    // Fallback for plain-http access where the async clipboard API is blocked.
    try {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.select()
      const ok = document.execCommand('copy')
      document.body.removeChild(ta)
      return ok
    } catch {
      return false
    }
  }
}

function CopyButton({ value, label }: { value: string; label: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <button
      type="button"
      onClick={() => {
        void copyText(value).then((ok) => {
          if (!ok) return
          setCopied(true)
          setTimeout(() => setCopied(false), 1500)
        })
      }}
      className="shrink-0 rounded border border-slate-200 bg-white px-2 py-1 text-xs font-medium text-slate-600 hover:bg-slate-50"
      aria-label={`Copy ${label}`}
    >
      {copied ? '✓ Copied' : 'Copy'}
    </button>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-[11px] font-semibold uppercase tracking-wide text-slate-400">{label}</dt>
      <dd className="mt-1 flex items-center gap-2">
        <code className="min-w-0 flex-1 break-all rounded bg-slate-100 px-2 py-1 text-xs text-slate-800">{value}</code>
        <CopyButton value={value} label={label} />
      </dd>
    </div>
  )
}

/** Shown after a successful create: everything needed to open + connect to the new instance. */
export function ConnectCard({ result, onDismiss }: ConnectCardProps) {
  const inst = result.instance
  if (!inst) return null

  const baseUrl = inst.domain
    ? `https://${inst.domain}`
    : `http://${window.location.hostname || 'localhost'}:${inst.port}`
  const adminUrl = `${baseUrl}/_/`
  const healthUrl = `${baseUrl}/api/health`
  const su = result.superuser
  const snippet = `import PocketBase from 'pocketbase'

const pb = new PocketBase('${baseUrl}')

// e.g. list records once you've added a collection:
// const records = await pb.collection('posts').getList(1, 20)`

  return (
    <section className="mb-6 overflow-hidden rounded-xl border border-emerald-200 bg-white shadow-sm">
      <div className="flex items-start justify-between gap-3 border-b border-emerald-100 bg-emerald-50 px-5 py-3">
        <div>
          <h2 className="text-sm font-semibold text-emerald-900">🎉 {inst.name} is live</h2>
          <p className="mt-0.5 text-xs text-emerald-800">
            PocketBase is installed and {inst.domain ? `served at ${inst.domain}` : `listening on port ${inst.port}`}. Here's how to connect.
          </p>
        </div>
        <button
          onClick={onDismiss}
          aria-label="Dismiss connect card"
          className="rounded px-2 py-1 text-emerald-700 hover:bg-emerald-100"
        >
          ✕
        </button>
      </div>

      <div className="grid gap-5 p-5 md:grid-cols-2">
        <div>
          <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">Endpoints</h3>
          <dl className="mt-2 space-y-3">
            <Row label="Admin UI" value={adminUrl} />
            <Row label="API base URL" value={baseUrl} />
            <Row label="Health check" value={healthUrl} />
          </dl>
          {result.schema && (
            <div className="mt-4">
              <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">
                Starter schema · {result.schema.title}
              </h3>
              <div className="mt-2 flex flex-wrap items-center gap-1.5">
                {result.schema.collections.map((c) => (
                  <code key={c} className="rounded bg-slate-100 px-2 py-0.5 text-xs text-slate-800">
                    {c}
                  </code>
                ))}
              </div>
              <p className="mt-2 text-xs text-slate-500">
                Created by PocketBase itself from plain migration files in{' '}
                <code className="rounded bg-slate-100 px-1">pb_migrations/</code> on first start —
                open Admin UI → Collections to change them.
              </p>
            </div>
          )}
          <p className="mt-3 text-xs text-slate-500">
            {inst.domain ? (
              <>
                DNS not pointing at this server yet? {adminUrl} starts working — and Caddy gets its
                certificate — as soon as the A record lands.
              </>
            ) : (
              <>
                No domain set — the instance is served on its port only. To give it one later, add it
                to <code className="rounded bg-slate-100 px-1">projects.conf</code> or re-run with a
                domain and restart Caddy.
              </>
            )}
          </p>
        </div>

        <div>
          <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">
            Superuser
          </h3>
          {su ? (
            <div className="mt-2 rounded-lg border border-slate-200 bg-slate-50 p-3">
              <dl className="space-y-2">
                <Row label="Email" value={su.email} />
                {su.generated && su.password ? (
                  <div>
                    <dt className="text-[11px] font-semibold uppercase tracking-wide text-amber-600">
                      Generated password — shown once
                    </dt>
                    <dd className="mt-1 flex items-center gap-2">
                      <code className="min-w-0 flex-1 break-all rounded bg-amber-100 px-2 py-1 text-xs font-semibold text-amber-900">
                        {su.password}
                      </code>
                      <CopyButton value={su.password} label="generated password" />
                    </dd>
                  </div>
                ) : (
                  <p className="text-xs text-slate-500">
                    Password: the one you entered. Locket never stores it.
                  </p>
                )}
              </dl>
              {su.generated && su.password && (
                <p className="mt-2 text-xs text-amber-700">
                  Copy this password now — Locket doesn't keep it and this card is gone once
                  dismissed. You can reset it any time by running{' '}
                  <code className="rounded bg-amber-100 px-1">pocketbase superuser upsert</code>.
                </p>
              )}
            </div>
          ) : (
            <p className="mt-2 text-xs text-slate-500">
              No superuser was created. Open the Admin UI above — PocketBase will ask you to create
              the first admin account there.
            </p>
          )}

          <h3 className="mt-4 text-xs font-semibold uppercase tracking-wide text-slate-400">
            JavaScript SDK
          </h3>
          <div className="mt-2 flex items-start gap-2">
            <pre className="min-w-0 flex-1 overflow-auto rounded-lg bg-slate-900 p-3 text-xs text-slate-100">{snippet}</pre>
            <CopyButton value={snippet} label="SDK snippet" />
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-end gap-2 border-t border-slate-100 px-5 py-3">
        <Button variant="ghost" onClick={onDismiss}>
          Done
        </Button>
        <a href={adminUrl} target="_blank" rel="noreferrer">
          <Button>Open Admin UI →</Button>
        </a>
      </div>
    </section>
  )
}
