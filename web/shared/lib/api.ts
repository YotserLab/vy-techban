const TOKEN_KEY = 'vy_techban_token'

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function setToken(token: string | null) {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token)
  } else {
    localStorage.removeItem(TOKEN_KEY)
  }
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers: Record<string, string> = { ...(options.headers as Record<string, string>) }
  if (options.body) headers['Content-Type'] = 'application/json'
  const token = getToken()
  if (token) headers['Authorization'] = `Bearer ${token}`
  const res = await fetch(path, { ...options, headers })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new ApiError(res.status, data.error ?? `HTTP ${res.status}`)
  }
  return data as T
}

export type User = {
  id: string
  providerId: string
  partnerId?: string
  email: string
  name: string
  role: string
  status: string
}

export type Partner = {
  id: string
  providerId: string
  slug: string
  name: string
  status: string
  createdAt: string
}

export type Person = {
  id: string
  providerId: string
  partnerId?: string
  kind: 'PF' | 'PJ'
  name: string
  document: string
  email?: string
  createdAt: string
}

export type Setting = {
  id: string
  key: string
  value: string
  version: number
  updatedAt: string
}

export type Proposal = {
  id: string
  title: string
  amountCents?: number
  status: string
  reason?: string
  createdAt: string
}

export type Tariff = {
  id: string
  name: string
  level: number
  percentBps: number
  fixedCents: number
  version: number
  active: boolean
}

export type Representative = {
  id: string
  name: string
  code: string
  status: string
}

export type Asset = {
  id: string
  kind: string
  serial: string
  model?: string
  status: string
  assignedTo?: string
}

export type Payment = {
  id: string
  method: string
  amountCents: number
  currency: string
  status: string
  sandbox: boolean
  createdAt: string
}

// WalletAccount mirrors wallet-service Account — balances are NOT
// embedded; fetch them per account via GET /wallet/accounts/{id}/balance.
export type WalletAccount = {
  id: string
  providerId: string
  personId?: string
  partnerId?: string
  kind: string
  currency: string
  createdAt: string
}

export type NotificationItem = {
  id: string
  channel: string
  recipient: string
  status: string
  createdAt: string
}

export type Plan = {
  id: string
  name: string
  description?: string
  monthlyCents: number
  active: boolean
}

export type Offer = {
  id: string
  partnerName: string
  title: string
  category: string
  pointsCost?: number
  priceCents?: number
  available: boolean
}

export type Receivable = {
  id: string
  accountId: string
  paymentId?: string
  amountCents: number
  dueDate: string
  status: string
  createdAt: string
}

export type SettlementRun = {
  id: string
  upTo: string
  settledCount: number
  settledCents: number
  createdAt: string
}

export type ReconciliationReport = {
  id: string
  period: string
  capturedCents: number
  settledCents: number
  divergentCount: number
  details?: string
  createdAt: string
}

export type Terminal = {
  id: string
  label: string
  capabilities: string
  status: string
  createdAt: string
}

export type Anticipation = {
  id: string
  providerId: string
  receivableId: string
  requestedCents: number
  feeBps: number
  netCents: number
  status: string
  createdAt: string
}

export type PlatformStatus = {
  status: string
  name?: string
  version?: string
  uptime_seconds?: number
  db?: string
  modules?: number
  time?: string
  maintenance?: {
    active: boolean
    windows?: MaintenanceWindow[]
  }
}

export type Ref = {
  id: string
  kind: string
  code: string
  name: string
  meta?: unknown
  active: boolean
  createdAt: string
}

export type MaintenanceWindow = {
  id: string
  title: string
  startsAt: string
  endsAt: string
  status: string
  createdAt: string
}

export type PaymentLink = {
  id: string
  kind: string
  amountCents: number
  currency: string
  description?: string
  token: string
  active: boolean
  uses?: number
  maxUses?: number
  expiresAt?: string
  createdAt?: string
}

export type UserInvite = {
  id: string
  email: string
  role: string
  token: string
  status: string
  expiresAt: string
}

export type PublicInvite = {
  email: string
  role: string
  providerName: string
  expiresAt: string
}

