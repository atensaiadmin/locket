export function StatusDot({ healthy, message }: { healthy: boolean; message?: string }) {
  const label = healthy ? 'healthy' : 'down'
  return (
    <span
      className="inline-flex shrink-0 items-center gap-1.5"
      title={message ? `${label} — ${message}` : label}
    >
      <span
        className={`inline-block h-2.5 w-2.5 rounded-full ${
          healthy ? 'bg-emerald-500' : 'bg-rose-500'
        }`}
      />
      <span className={healthy ? 'text-emerald-700' : 'text-rose-700'}>{label}</span>
    </span>
  )
}
