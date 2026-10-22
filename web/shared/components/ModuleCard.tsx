import { StatusBadge } from './StatusBadge'

export function ModuleCard({ title, description, status }: { title: string; description: string; status: 'implemented' | 'planned' }) {
  return (
    <article className="rounded-xl border border-ink-700 bg-ink-900 p-5 transition-colors hover:border-ink-600">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h3 className="text-[15px] font-medium text-fg-100">{title}</h3>
          <p className="mt-1 text-sm leading-relaxed text-fg-500">{description}</p>
        </div>
        <StatusBadge status={status === 'implemented' ? 'implemented' : 'planned'} />
      </div>
    </article>
  )
}
