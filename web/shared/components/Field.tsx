const control =
  'mt-1.5 w-full rounded-lg border border-ink-600 bg-ink-950 px-3 py-2 text-sm text-fg-100 placeholder:text-fg-600 outline-none transition-colors focus:border-acc-400/70'

export function Field({ label, ...props }: { label: string } & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label className="block text-sm">
      <span className="text-[13px] text-fg-500">{label}</span>
      <input {...props} className={control} />
    </label>
  )
}

export function Select({ label, options, ...props }: { label: string; options: { value: string; label: string }[] } & React.SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <label className="block text-sm">
      <span className="text-[13px] text-fg-500">{label}</span>
      <select {...props} className={control}>
        {options.map((o) => (
          <option key={o.value} value={o.value}>{o.label}</option>
        ))}
      </select>
    </label>
  )
}
