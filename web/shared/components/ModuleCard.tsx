import { StatusBadge } from './StatusBadge'

export function ModuleCard({ title, description, status }: { title: string; description: string; status: 'implemented' | 'planned' }) {
  return (
    <article className="rounded-xl border border-slate-800 bg-slate-900/50 p-5">
      <div className="flex items-start justify-between">
        <div>
          <h3 className="text-base font-medium">{title}</h3>
          <p className="mt-1 text-sm text-slate-400">{description}</p>
        </div>
        <StatusBadge status={status === 'implemented' ? 'implemented' : 'planned'} />
      </div>
    </article>
  )
}
