const styles: Record<string, { dot: string; text: string }> = {
  operational: { dot: 'bg-ok-400', text: 'text-ok-400' },
  implemented: { dot: 'bg-ok-400', text: 'text-ok-400' },
  planned: { dot: 'bg-warn-400', text: 'text-warn-400' },
  degraded: { dot: 'bg-bad-400', text: 'text-bad-400' },
  stock: { dot: 'bg-fg-600', text: 'text-fg-500' },
  assigned: { dot: 'bg-info-400', text: 'text-info-400' },
  active: { dot: 'bg-ok-400', text: 'text-ok-400' },
  returned: { dot: 'bg-warn-400', text: 'text-warn-400' },
  retired: { dot: 'bg-bad-400', text: 'text-bad-400' },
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

export function StatusBadge({ status }: { status: string }) {
  const s = styles[status] ?? { dot: 'bg-fg-600', text: 'text-fg-500' }
  return (
    <span className={`inline-flex items-center gap-1.5 rounded-full border border-ink-600 bg-ink-850 px-2.5 py-0.5 text-xs font-medium ${s.text}`}>
      <span className={`size-1.5 rounded-full ${s.dot}`} />
      {labels[status] ?? status}
    </span>
  )
}
