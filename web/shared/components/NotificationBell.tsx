import { useCallback, useEffect, useState } from 'react'
import { Bell, Mail, MessageSquare, Smartphone, X } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { api } from '@shared/lib/api'

// Notification mirrors the notification-service contract
// (GET /api/v1/notifications → { notifications: [...] }).
type Notification = {
  id: string
  providerId: string
  channel: string
  recipient: string
  subject?: string
  body: string
  status: string
  sentAt?: string
  createdAt: string
}

const POLL_MS = 30_000
const MAX_FAILURES = 3

const seenKey = (tenant?: string, userEmail?: string) =>
  `vy_notif_seen_${tenant ?? userEmail ?? 'session'}`

const channelIcon = (channel: string): LucideIcon => {
  switch (channel.toLowerCase()) {
    case 'email':
    case 'mail':
      return Mail
    case 'sms':
    case 'push':
    case 'mobile':
    case 'in-app':
      return Smartphone
    default:
      return MessageSquare
  }
}

const statusStyle = (status: string): string => {
  switch (status) {
    case 'sent':
      return 'text-ok-400'
    case 'pending':
      return 'text-warn-400'
    default:
      return 'text-fg-500'
  }
}

const statusLabel = (status: string): string => {
  switch (status) {
    case 'sent':
      return 'enviada'
    case 'pending':
      return 'pendente'
    default:
      return status
  }
}

const rtf = new Intl.RelativeTimeFormat('pt-BR', { numeric: 'auto' })

// relativeTime renders "há 5 min", "há 2 h", "ontem" style labels.
function relativeTime(iso: string): string {
  const t = Date.parse(iso)
  if (!Number.isFinite(t)) return ''
  const diffSec = Math.round((t - Date.now()) / 1000)
  const abs = Math.abs(diffSec)
  if (abs < 60) return rtf.format(Math.trunc(diffSec), 'second')
  if (abs < 3600) return rtf.format(Math.trunc(diffSec / 60), 'minute')
  if (abs < 86400) return rtf.format(Math.trunc(diffSec / 3600), 'hour')
  if (abs < 86400 * 30) return rtf.format(Math.trunc(diffSec / 86400), 'day')
  return rtf.format(Math.trunc(diffSec / (86400 * 30)), 'month')
}

// NotificationBell is the topbar notification center: a bell button with an
// unread badge (items newer than the per-tenant last-seen timestamp kept in
// localStorage — the API has no read marker) and a dropdown panel listing
// recent notifications. It polls every 30s and hides itself when the API
// keeps failing (e.g. 403 without the notifications:read scope).
export function NotificationBell({ tenant, userEmail }: { tenant?: string; userEmail?: string }) {
  const [notifications, setNotifications] = useState<Notification[]>([])
  const [open, setOpen] = useState(false)
  const [gone, setGone] = useState(false)
  const [lastSeen, setLastSeen] = useState<number>(() =>
    Number(localStorage.getItem(seenKey(tenant, userEmail)) ?? 0),
  )
  // Baseline captured when the panel opens: items newer than it were unread
  // at that moment and stay highlighted while the panel is open.
  const [baseline, setBaseline] = useState(0)

  const markSeen = useCallback(() => {
    const now = Date.now()
    setLastSeen(now)
    localStorage.setItem(seenKey(tenant, userEmail), String(now))
  }, [tenant, userEmail])

  useEffect(() => {
    let cancelled = false
    let failures = 0
    const load = () => {
      api<{ notifications: Notification[] }>('/api/v1/notifications')
        .then((data) => {
          if (cancelled) return
          failures = 0
          setNotifications(data.notifications ?? [])
        })
        .catch(() => {
          if (cancelled) return
          failures += 1
          setNotifications([])
          if (failures >= MAX_FAILURES) setGone(true)
        })
    }
    load()
    const timer = setInterval(load, POLL_MS)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [])

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [open])

  if (gone) return null

  const unread = notifications.filter((n) => Date.parse(n.createdAt) > lastSeen).length

  return (
    <>
      <button
        onClick={() => {
          setOpen((v) => {
            if (!v) {
              setBaseline(lastSeen)
              markSeen()
            }
            return !v
          })
        }}
        className="relative grid size-9 place-items-center rounded-lg border border-ink-600 text-fg-300 transition-colors hover:border-ink-700 hover:bg-ink-850 hover:text-fg-100"
        aria-label="Notificações"
        title="Notificações"
      >
        <Bell size={15} strokeWidth={1.75} />
        {unread > 0 && (
          <span className="absolute -right-1.5 -top-1.5 grid min-w-4 place-items-center rounded-full bg-acc-400 px-1 font-mono text-[10px] font-semibold leading-4 text-ink-950">
            {unread > 99 ? '99+' : unread}
          </span>
        )}
      </button>

      {open && (
        <>
          <button
            className="fixed inset-0 z-40 cursor-default"
            aria-label="Fechar notificações"
            onClick={() => setOpen(false)}
          />
          <aside className="fixed right-6 top-16 z-50 flex max-h-[70vh] w-80 flex-col overflow-hidden rounded-xl border border-ink-700 bg-ink-900 shadow-2xl shadow-black/50">
            <div className="flex items-center justify-between border-b border-ink-700 px-4 py-3">
              <p className="text-sm font-semibold tracking-tight">Notificações</p>
              <button
                onClick={() => setOpen(false)}
                className="grid size-7 place-items-center rounded-md text-fg-500 transition-colors hover:bg-ink-800 hover:text-fg-100"
                aria-label="Fechar"
              >
                <X size={14} strokeWidth={1.75} />
              </button>
            </div>
            <ul className="flex-1 overflow-y-auto">
              {notifications.length === 0 ? (
                <li className="px-4 py-8 text-center text-sm text-fg-500">Nenhuma notificação</li>
              ) : (
                notifications.map((n) => {
                  const Icon = channelIcon(n.channel)
                  const isUnread = Date.parse(n.createdAt) > baseline
                  return (
                    <li key={n.id} className="flex gap-3 border-b border-ink-800 px-4 py-3 last:border-b-0">
                      <span className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-lg bg-ink-800 text-fg-500">
                        <Icon size={14} strokeWidth={1.75} />
                      </span>
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <p className={`truncate text-sm font-medium ${isUnread ? 'text-fg-100' : 'text-fg-300'}`}>
                            {n.subject || n.channel || 'Notificação'}
                          </p>
                          {isUnread && <span className="size-1.5 shrink-0 rounded-full bg-acc-400" />}
                        </div>
                        <p className="mt-0.5 line-clamp-2 text-xs text-fg-500">{n.body}</p>
                        <div className="mt-1.5 flex items-center gap-2 font-mono text-[10px]">
                          <span className="text-fg-600">{relativeTime(n.createdAt)}</span>
                          <span className={statusStyle(n.status)}>{statusLabel(n.status)}</span>
                        </div>
                      </div>
                    </li>
                  )
                })
              )}
            </ul>
          </aside>
        </>
      )}
    </>
  )
}
