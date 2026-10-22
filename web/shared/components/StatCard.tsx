import type { ReactNode } from 'react'

export function StatCard({ label, value, sub }: { label: string; value: number | string; sub?: ReactNode }) {
  return (
    <div className="relative overflow-hidden rounded-xl border border-ink-700 bg-ink-900 p-5">
      <span className="absolute inset-x-0 top-0 h-px bg-gradient-to-r from-acc-400/60 via-ink-600 to-transparent" />
      <p className="text-[13px] text-fg-500">{label}</p>
      <p className="mt-2 font-mono text-[26px] font-semibold leading-none tracking-tight text-fg-100">{value}</p>
      {sub && <p className="mt-2 text-xs text-fg-600">{sub}</p>}
    </div>
  )
}
