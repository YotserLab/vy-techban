export function StatusBadge({ status }: { status: string }) {
  const styles: Record<string, string> = {
    operational: 'border-emerald-800 bg-emerald-900/40 text-emerald-300',
    implemented: 'border-emerald-800 bg-emerald-900/40 text-emerald-300',
    planned: 'border-amber-800 bg-amber-900/40 text-amber-300',
    degraded: 'border-red-800 bg-red-900/40 text-red-300',
    // Asset lifecycle states.
    stock: 'border-slate-700 bg-slate-900/60 text-slate-300',
    assigned: 'border-sky-800 bg-sky-900/40 text-sky-300',
    active: 'border-emerald-800 bg-emerald-900/40 text-emerald-300',
    returned: 'border-amber-800 bg-amber-900/40 text-amber-300',
    retired: 'border-red-800 bg-red-900/40 text-red-300',
  }
  const labels: Record<string, string> = {
    operational: 'Operacional',
    implemented: 'Implementado',
    planned: 'Planejado',
    degraded: 'Degradado',
    stock: 'Estoque',
    assigned: 'Atribuído',
    active: 'Ativo',
    returned: 'Devolvido',
    retired: 'Baixado',
  }
  const fallback = 'border-slate-700 bg-slate-900/60 text-slate-300'
  return (
    <span className={`inline-flex rounded-full border px-2.5 py-0.5 text-xs font-medium ${styles[status] ?? fallback}`}>
      {labels[status] ?? status}
    </span>
  )
}
