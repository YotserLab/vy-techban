export function DataTable({ headers, rows, empty }: { headers: string[]; rows: React.ReactNode[][]; empty: string }) {
  return (
    <div className="overflow-x-auto rounded-xl border border-ink-700 bg-ink-900">
      <table className="w-full text-left text-sm">
        <thead>
          <tr className="border-b border-ink-700 bg-ink-850/60">
            {headers.map((h) => (
              <th key={h} className="px-4 py-2.5 text-xs font-medium text-fg-500">{h}</th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-ink-700/70">
          {rows.length === 0 ? (
            <tr>
              <td colSpan={headers.length} className="px-4 py-10 text-center text-sm text-fg-600">{empty}</td>
            </tr>
          ) : (
            rows.map((row, i) => (
              <tr key={i} className="transition-colors hover:bg-ink-850/60">
                {row.map((cell, j) => (
                  <td key={j} className="px-4 py-3 text-fg-300">{cell}</td>
                ))}
              </tr>
            ))
          )}
        </tbody>
      </table>
    </div>
  )
}
