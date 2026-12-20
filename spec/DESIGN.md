# Design (generated; do not edit)

> Sandbox white-label payment platform spanning authenticated edge, tenancy, commercial, payments, wallets, settlement, benefits, notifications, audit and operations.  (size L)

## Architecture

```mermaid
graph TD
  GW[api-gateway] --> IAM[authn/authz services]
  GW --> TEN[provider/person services]
  GW --> COM[commercial-service]
  GW --> EQP[equipment-service]
  GW --> PRD[products-service]
  GW --> PAY[charge/link/debit/vault services]
  GW --> WAL[wallet-service]
  GW --> SET[settlement-service]
  GW --> BEN[benefits-service]
  GW --> NTF[notification-service]
  GW --> WHL[whitelabel-service]
  PRD --> TEN
  BEN --> TEN
  SET --> WAL
  SET --> PAY
  COM --> OUT[(service outboxes)]
  IAM --> OUT
  TEN --> OUT
  EQP --> OUT
  PRD --> OUT
  PAY --> OUT
  WAL --> OUT
  SET --> OUT
  BEN --> OUT
  NTF --> OUT
  WHL --> OUT
  OUT --> NATS[NATS JetStream]
  NATS --> AUD[audit-service]
  NATS --> NTF
  NATS --> GWRT[realtime fan-out]
```

**Stack:**

- **backend**: Go with net/http, database/sql and log/slog
- **database**: PostgreSQL with one database per service and goose migrations
- **messaging**: NATS JetStream with transactional outbox relay
- **observability**: OpenTelemetry traces, Prometheus metrics, Grafana dashboards and Jaeger
- **orchestration**: podman-compose using the Compose file format for development and Kubernetes manifests for chaos testing
- **frontend**: React SPAs outside this backend adoption scope

**Structure:**

- `pkg/platform`
- `services/api-gateway`
- `services/audit-service`
- `services/authn-service`
- `services/authz-service`
- `services/benefits-service`
- `services/charge-service`
- `services/commercial-service`
- `services/debit-service`
- `services/equipment-service`
- `services/link-service`
- `services/notification-service`
- `services/person-service`
- `services/products-service`
- `services/provider-service`
- `services/settlement-service`
- `services/vault-service`
- `services/wallet-service`
- `services/whitelabel-service`

**External systems:**

- api-gateway
- person-service
- audit-service
- charge-service-api
- charge-service-command-worker

## Decisions

### D01: Go net/http, database/sql and slog without a web framework

**Because:** constraints: small case-study team and production-oriented transparency

**Rejected:** framework-centric hexagonal implementations

**Accepted loss:** more explicit wiring in every cmd/<service>/main.go

**Revisit when:** routing or validation duplication becomes a measured maintenance cost

### D02: PostgreSQL database-per-service with goose migrations owned by each service

**Because:** NF05 tenant isolation and the microservices case-study constraint

**Rejected:** one shared database with service-owned schemas

**Accepted loss:** cross-service references are text projections without foreign keys

**Revisit when:** operational cost outweighs boundary isolation in the case study

### D03: NATS JetStream receives domain events only through the transactional outbox relay

**Because:** NF01 forbids dual-write loss between database mutation and event publication

**Rejected:** direct publish after commit or publish inside the request transaction

**Accepted loss:** events are at-least-once and require idempotent consumers

**Revisit when:** a broker-supported exactly-once transaction model is adopted

### D04: Every service uses hexagonal ports and adapters with dependencies wired in cmd/<service>/main.go

**Because:** the architecture constraint requires domain purity and testable boundaries

**Rejected:** global singletons or direct adapter imports from domain code

**Accepted loss:** more interface boilerplate in small services

**Revisit when:** a service becomes large enough to need module-internal composition

### D05: JWT claims carry provider tenant and scopes; services enforce scopes locally and never trust forgeable identity headers

**Because:** NF05 and A03 require tenant-safe authorization without a hot-path authz call

**Rejected:** per-request introspection for every authenticated call

**Accepted loss:** revocation latency exists until token expiration or introspection is added

**Revisit when:** high-risk operations require immediate revocation

### D06: All acquirer and financial-product integrations are deterministic sandbox adapters

**Because:** constraints forbid real-acquirer-network access and pan-storage in this case study

**Rejected:** live provider credentials or external network calls

**Accepted loss:** production provider certification is not proven

**Revisit when:** a homologated provider contract and credentials exist

### D07: Microservices are intentionally fine-grained for the architecture case study

**Because:** constraints prioritize observable service boundaries, NF02 isolation and chaos-engineering validation

**Rejected:** modular monolith or coarse-grained services

**Accepted loss:** higher deployment and operational complexity

**Revisit when:** the case changes from architecture study to cost-sensitive production

### D08: Internal HTTP clients use platform.ResilientClient with timeout, bounded retry and circuit breaker

**Because:** NF02 requires failure isolation between services

**Rejected:** unbounded retries or direct net/http calls per adapter

**Accepted loss:** non-idempotent writes need explicit idempotency before retry

**Revisit when:** service-level policies need per-route tuning from production metrics

### D09: Audit consumes domain events from JetStream into an immutable audit trail

**Because:** financial and administrative actions need independent queryable history

**Rejected:** relying only on mutable service tables or application logs

**Accepted loss:** audit is eventually consistent

**Revisit when:** compliance requires synchronous audit writes

### D10: OpenTelemetry, Prometheus, Grafana and Jaeger are mandatory service infrastructure

**Because:** NF04 requires correlated traces, metrics and health visibility in a distributed system

**Rejected:** logs-only troubleshooting

**Accepted loss:** extra local infrastructure containers

**Revisit when:** the observability backend is outsourced

### D11: Secrets and credentials are supplied through environment variables or secret stores, never source code

**Because:** security constraints for a production-oriented payment case study

**Rejected:** committed development credentials or hard-coded secrets

**Accepted loss:** local setup requires environment composition

**Revisit when:** a managed secret store is introduced

### D12: Go dependencies are pinned through go.mod and go.sum and scanned before publication

**Because:** supply-chain integrity is required for payment-adjacent software

**Rejected:** floating dependency versions

**Accepted loss:** dependency updates require explicit maintenance

**Revisit when:** automated dependency update tooling is adopted

### D13: SQL access uses database/sql parameterized statements owned by repository adapters

**Because:** injection resistance and hexagonal isolation are required

**Rejected:** string-concatenated SQL or domain-layer query building

**Accepted loss:** repository code is explicit and repetitive

**Revisit when:** query complexity justifies a controlled query builder

### D14: Kubernetes manifests declare readiness, resource limits and replicas for chaos validation

**Because:** NF02 and the production-oriented constraint require behavior under failure to be observable

**Rejected:** single unreplicated local processes as the only validation target

**Accepted loss:** manifest maintenance duplicates service metadata

**Revisit when:** a deployment platform generates these manifests

### D15: Domain timestamps are stored and emitted as UTC RFC3339 text

**Because:** financial ordering and reconciliation need one unambiguous time representation

**Rejected:** local-time or mixed timestamp formats

**Accepted loss:** presentation layers must convert time zones

**Revisit when:** a typed database migration standard replaces text timestamps

### D16: Externally exposed identifiers are random platform-generated text IDs

**Because:** tenant-safe opaque identifiers avoid leaking sequence or volume information

**Rejected:** sequential numeric ids in public APIs

**Accepted loss:** database locality is worse than ordered identifiers

**Revisit when:** write volume makes index locality measurable

### D17: GoF structures are internal domain seams: Builder for proposal/contract construction, Factory for payment-method families, Strategy for fee calculation, Command for async transaction/refund requests and Template Method for settlement pipelines

**Because:** the requested restructuring must increase variation points without weakening NF01 outbox atomicity or NF02 failure isolation

**Rejected:** framework-level inheritance or cross-service shared base classes

**Accepted loss:** more small domain types and wiring in the five affected services

**Revisit when:** a pattern proves indirection without a real variation point

### D18: Charge commands use the service-owned CHARGE_EVENTS JetStream stream with command subjects, a filtered durable consumer, publish message IDs and idempotent handlers

**Because:** commands must survive process failure while NF01 keeps domain mutations event-consistent and redelivery must not duplicate money movement

**Rejected:** a separate overlapping commands stream or an in-memory queue

**Accepted loss:** the legacy stream name remains EVENTS even though it also carries service-owned commands

**Revisit when:** NATS object storage or a non-overlapping stream migration is introduced

### D19: The sandbox MDR strategy is zero-fee by default and provider/product fee algorithms remain deterministic injected strategies

**Because:** no adopted business rule defines real acquirer MDR rates and constraints forbid real acquirer calls

**Rejected:** inventing production MDR rates in the case study

**Accepted loss:** the strategy seam is structural until a homologated tariff model exists

**Revisit when:** provider-specific MDR rules are approved

### D20: Sandbox refunds are full-payment refunds processed asynchronously by charge-service

**Because:** PAY-R15b limits scope to a testable refund side effect without inventing partial-refund accounting

**Rejected:** partial refunds or real chargeback simulation

**Accepted loss:** partial refund operations remain unsupported

**Revisit when:** partial refund ledger semantics are specified

### D21: Public service APIs are versioned under /api/v1 and internal service-to-service APIs under /internal/v1

**Because:** the edge needs a stable public contract while cluster-only endpoints remain explicitly non-public

**Rejected:** unversioned endpoint paths or exposing internal endpoints through the gateway

**Accepted loss:** breaking contract changes require a future parallel API version

**Revisit when:** a v2 public contract is needed

### D22: HTTP adapters use the platform JSON error envelope {"error": message} with sentinel-error-to-status mapping

**Because:** clients need a small consistent failure contract across fine-grained services

**Rejected:** service-specific error schemas or leaking infrastructure details

**Accepted loss:** field-level validation metadata is not represented

**Revisit when:** public clients require machine-readable validation fields

### D23: Payment lifecycle guards are represented as explicit State objects in charge-service

**Because:** PAY-R03 and PAY-R15b share terminal-state invariants that were split between a transition map and refund flow

**Rejected:** duplicating transition maps per entrypoint or exposing state objects outside the domain

**Accepted loss:** a small amount of additional domain structure is needed for a finite lifecycle

**Revisit when:** payment lifecycle gains enough distinct behavior to justify richer per-state operations

### D24: Charge command validation is an ordered Chain of Responsibility inside the domain

**Because:** PAY-R15a validation must stay consistent before enqueueing and after JetStream redelivery while remaining extensible

**Rejected:** one growing validate method with duplicated command-type branches

**Accepted loss:** small validator types add indirection for a currently short validation chain

**Revisit when:** validators need command-specific asynchronous dependencies

### D25: Settlement saga collaborators are coordinated by a domain Mediator while pipeline template methods retain the fixed algorithm order

**Because:** SET-R04 and SET-R09 coordinate store, wallet and charge collaborators that should not know about each other

**Rejected:** letting pipeline steps orchestrate unrelated collaborators directly or merging mediator and service responsibilities

**Accepted loss:** the mediator duplicates some application-service vocabulary while integration remains small

**Revisit when:** settlement gains independent asynchronous participants or process-manager semantics

### D26: Internal HTTP resilience is composed through Decorator wrappers around a JSON transport

**Because:** retry, circuit breaking and metrics are separable resilience behaviors required by NF02 without changing service contracts

**Rejected:** keeping all resilience behavior embedded in one monolithic client implementation

**Accepted loss:** call construction is more explicit and requires tests to preserve ordering

**Revisit when:** service-mesh or gRPC adoption moves resilience out of process


## Data Model

### Representative

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, user_id: text null, name: text not null, code: text not null unique per provider, status: text default active, created_at: timestamp utc

### Proposal

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, person_id: text null cross-service, title: text not null, amount_cents: bigint null, status: text workflow, reason: text null, created_by: text null, decided_by: text null, decided_at: timestamp null, created_at: timestamp utc, updated_at: timestamp utc

### Tariff

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, name: text not null, level: integer >= 0, percent_bps: integer 0..10000, fixed_cents: integer >= 0, version: integer default 1, active: boolean, created_at: timestamp utc

### Lead

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, name: text not null, region: text null, stage: text funnel, owner_id: text null, notes: text null, created_at: timestamp utc, updated_at: timestamp utc

### Quote

Fields: kind: text product kind, amount_cents: bigint > 0, fee_bps: bigint deterministic, premium_cents: bigint calculated, currency: text BRL, reference: text deterministic, sandbox: boolean true

### Contract

Fields: id: text pk, provider_id: text tenant not null, kind: text product kind, person_id: text null cross-service, external_ref: text null, status: text workflow, premium_cents: bigint >= 0 null, created_at: timestamp utc

### Payment

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, person_id: text null cross-service, method: text card|pix|boleto, amount_cents: bigint > 0, currency: text default BRL, status: text workflow, sandbox: boolean true, external_id: text null, idempotency_key: text unique per provider, created_at: timestamp utc, updated_at: timestamp utc

### Capture

Fields: id: text pk, provider_id: text tenant not null, terminal_id: text null cross-service, payment_id: text fk payments, channel: text digital|physical, idempotency_key: text unique per provider, created_at: timestamp utc

### PaymentLink

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, kind: text static|recurring, amount_cents: bigint > 0, currency: text default BRL, description: text null, token: text unique, active: boolean, max_uses: bigint null positive, uses: bigint default 0, expires_at: timestamp null, created_at: timestamp utc

### RecurringDebit

Fields: id: text pk, provider_id: text tenant not null, person_id: text cross-service, plan_id: text null, amount_cents: bigint > 0, day_of_month: integer 1..28, status: text default active, next_run: timestamp null, created_at: timestamp utc

### CardToken

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, person_id: text null cross-service, token: text unique, brand: text derived, last4: text derived, exp_month: integer null, exp_year: integer null, status: text default active, created_at: timestamp utc

### Account

Fields: id: text pk, provider_id: text tenant not null, person_id: text null cross-service, partner_id: text null, kind: text default settlement, currency: text default BRL, created_at: timestamp utc

### LedgerEntry

Fields: id: text pk, provider_id: text tenant not null, account_id: text fk wallet_accounts, direction: text credit|debit, amount_cents: bigint > 0, reference: text null, payment_id: text null unique per provider, created_at: timestamp utc

### ScheduledPayment

Fields: id: text pk, provider_id: text tenant not null, account_id: text fk wallet_accounts, beneficiary: text not null, amount_cents: bigint > 0, scheduled_for: timestamp, status: text default scheduled, created_by: text null, created_at: timestamp utc

### Receivable

Fields: id: text pk, provider_id: text tenant not null, account_id: text cross-service, payment_id: text null cross-service, amount_cents: bigint > 0, due_date: timestamp, status: text scheduled|settling|settled, created_at: timestamp utc

### SettlementRun

Fields: id: text pk, provider_id: text tenant not null, up_to: timestamp, settled_count: integer, settled_cents: bigint, created_by: text null, created_at: timestamp utc

### AnticipationRequest

Fields: id: text pk, provider_id: text tenant not null, receivable_id: text fk receivables, requested_cents: bigint > 0, fee_bps: bigint 0..10000, net_cents: bigint calculated, status: text simulated, created_at: timestamp utc

### ReconciliationReport

Fields: id: text pk, provider_id: text tenant not null, period: text null, captured_cents: bigint, settled_cents: bigint, divergent_count: integer, details: text null, created_by: text null, created_at: timestamp utc

### Refund

Fields: id: text pk, provider_id: text tenant not null, payment_id: text fk payments, amount_cents: bigint > 0, status: text processed, idempotency_key: text unique per provider, created_at: timestamp utc, processed_at: timestamp utc

### Asset

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, kind: text lowercase not null, serial: text unique per provider, model: text null, status: text stock|assigned|active|returned|retired, assigned_to: text null, created_at: timestamp utc, updated_at: timestamp utc

### AuditEvent

Fields: id: text pk, provider_id: text tenant null, stream: text not null, seq: bigint not null, subject: text not null, payload: json text not null, received_at: timestamp utc

### CheckoutPage

Fields: token: text credential, method: text pix|boleto|card, amount_cents: bigint positive, description: text

### Grant

Fields: id: text pk, provider_id: text tenant not null, user_id: text not null, account_id: text not null, created_at: timestamp utc

### Invite

Fields: id: text pk, provider_id: text tenant not null, email: text not null, role: text not null, token: text unique secret, status: text pending|accepted|revoked|expired, expires_at: timestamp utc, accepted_at: timestamp null, created_by: text null, created_at: timestamp utc

### MaintenanceWindow

Fields: id: text pk, provider_id: text tenant not null, title: text not null, starts_at: timestamp utc, ends_at: timestamp utc, status: text scheduled|active|closed, created_at: timestamp utc

### Notification

Fields: id: text pk, provider_id: text tenant not null, channel: text not null, recipient: text not null, subject: text null, body: text not null, status: text pending|sent, dispatched_at: timestamp null, sent_at: timestamp null, created_at: timestamp utc

### Offer

Fields: id: text pk, provider_id: text tenant not null, partner_name: text not null, title: text not null, category: text not null, points_cost: bigint null, price_cents: bigint null, available: boolean, acquisition_source: text null, created_at: timestamp utc

### OfferConsent

Fields: id: text pk, provider_id: text tenant not null, offer_id: text not null, person_id: text cross-service not null, source: text not null, granted: boolean, created_at: timestamp utc

### Partner

Fields: id: text pk, provider_id: text tenant not null, slug: text unique per provider, name: text not null, status: text active|suspended|offboarded, created_at: timestamp utc

### Person

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, kind: text pf|pj, name: text not null, document: text unique per provider, email: text null, status: text active, created_at: timestamp utc

### Plan

Fields: id: text pk, provider_id: text tenant not null, name: text unique per provider, description: text null, monthly_cents: bigint >= 0, active: boolean, created_at: timestamp utc

### PlatformStatus

Fields: overall: text ok|degraded, services: map service health, time: timestamp utc

### PointsAccount

Fields: id: text pk, provider_id: text tenant not null, person_id: text cross-service not null, created_at: timestamp utc

### PointsEntry

Fields: id: text pk, provider_id: text tenant not null, account_id: text not null, direction: text earn|redeem|expire, points: bigint positive, reason: text null, created_at: timestamp utc

### Provider

Fields: id: text pk, slug: text globally unique lowercase, name: text not null, status: text active, created_at: timestamp utc

### RealtimeEnvelope

Fields: subject: text not null, event: json payload, time: timestamp utc

### Ref

Fields: id: text pk, provider_id: text tenant not null, kind: text brand|arrangement|bank|acquirer|mcc, code: text unique per provider/kind, name: text not null, meta: text, active: boolean, created_at: timestamp utc

### Relationship

Fields: id: text pk, provider_id: text tenant not null, person_id: text not null, related_id: text not null, kind: text not null, created_at: timestamp utc

### Route

Fields: prefix: text not null, upstream: text service name

### Session

Fields: token: text pk secret, user_id: text not null, expires_at: timestamp utc, created_at: timestamp utc

### Setting

Fields: id: text pk, owner_kind: text provider|partner, owner_id: text not null, key: text closed catalog, value: text <= 4000 chars, version: integer increments, updated_by: text null, updated_at: timestamp utc, created_at: timestamp utc

### Terminal

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, asset_id: text null, label: text unique per provider, capabilities: csv card|contactless|pix|qr, status: text registered, created_at: timestamp utc

### User

Fields: id: text pk, provider_id: text tenant not null, partner_id: text null, email: text unique per provider, name: text not null, password_hash: bcrypt text, role: text catalog, status: text active|blocked, created_at: timestamp utc

### MFAEnrollment

Fields: user_id: text pk cross-service user, secret: text secret not null, enabled: boolean default false, created_at: timestamp utc

### SettingHistory

Fields: id: text pk, setting_id: text not null, owner_kind: text provider|partner, owner_id: text not null, key: text closed catalog, value: text <= 4000 chars, version: integer, changed_by: text null, created_at: timestamp utc


## Data Flows

### create-proposal

**Happy path:** backoffice -> api-gateway -> commercial-service [COM-R03] -> commercial DB

**decision -> commercial-service [COM-R04, COM-R05] -> outbox -> JetStream -> audit-service**

### pay-link

**Happy path:** payer -> api-gateway -> link-service [PAY-R07, PAY-R08] -> charge-service [PAY-R01, PAY-R02] -> charge DB

**on failure: link request fails before consuming a use**

### settle-receivable

**Happy path:** operator -> api-gateway -> settlement-service [SET-R02, SET-R03] -> wallet-service [WAL-R03, WAL-R06] -> settlement DB [SET-R04]

**on failure: settlement compensates claim -> scheduled**

### tokenize-card

**Happy path:** operator -> api-gateway -> vault-service [PAY-R11, PAY-R12] -> vault DB

**PAN remains in memory only and never enters outbox or logs [NF03]**

### queue-refund

**Happy path:** operator -> api-gateway -> charge-service API [PAY-R15a] -> JetStream charge.command.refund -> charge command worker [PAY-R15b] -> charge DB -> outbox -> audit-service

**on failure: worker negatively acknowledges -> JetStream redelivery -> idempotent retry [PAY-R15c]**

### login

**Happy path:** client -> api-gateway -> authn-service [IAM-R01-IAM-R04] -> provider-service [TEN-R02] -> authz-service [IAM-R11] -> JWT

### record-offer-consent

**Happy path:** operator -> api-gateway -> benefits-service [BEN-R05, BEN-R06] -> person-service existence check -> benefits DB -> outbox -> audit-service

### audit-event

**Happy path:** service transaction -> service outbox [NF01] -> JetStream -> audit consumer [AUD-R01, AUD-R02] -> audit DB

**on failure: negative acknowledgement -> redelivery -> idempotent replay**

### event-notification

**Happy path:** service outbox -> JetStream -> notification consumer [NTF-R02] -> notification DB

**on failure: negative acknowledgement -> redelivery [NTF-R03]**


## Interfaces

- `POST /api/v1/proposals`: commercial proposal creation -> COM-R03
- `POST /api/v1/proposals/{id}/decision`: commercial proposal decision -> COM-R04, COM-R05
- `GET /api/v1/products/quote`: deterministic product quote -> PRD-R01, PRD-R02, PRD-R03
- `POST /api/v1/products/contracts`: product contract creation -> PRD-R05, PRD-R06
- `POST /api/v1/payments`: sandbox payment authorization -> PAY-R01, PAY-R02
- `POST /api/v1/captures`: atomic sandbox capture -> PAY-R04, PAY-R05
- `POST /api/v1/pay/{token}`: public payment-link checkout -> PAY-R08, PAY-R09
- `POST /api/v1/vault/tokens`: card tokenization -> PAY-R11, PAY-R12
- `POST /internal/v1/entries`: wallet posting used by sibling services -> WAL-R03, WAL-R04, WAL-R06
- `POST /api/v1/settlements/run`: settlement saga execution -> SET-R02, SET-R03, SET-R04
- `POST /api/v1/reconciliation/run`: charge versus settlement reconciliation -> SET-R09
### `commercial.proposal.decided` [event]

**Flow:** commercial → audit-service

**Rules:** COM-R05

**Idempotency:** audit records stream and sequence exactly once

**On failure:** outbox relay retries publication; audit consumer negatively acknowledges transient failures

### `products.contract.cancelled` [event]

**Flow:** products → audit-service

**Rules:** PRD-R07

**Idempotency:** audit records stream and sequence exactly once

**On failure:** outbox relay retries publication; audit consumer negatively acknowledges transient failures

### `charge.payment.created` [event]

**Flow:** payments → audit-service

**Rules:** PAY-R01

**Idempotency:** audit records stream and sequence exactly once

**On failure:** outbox relay retries publication; audit consumer negatively acknowledges transient failures

### `wallet.entry.posted` [event]

**Flow:** wallet → audit-service

**Rules:** WAL-R06

**Idempotency:** payment_id uniqueness allows safe producer retry; audit deduplicates by stream sequence

**On failure:** outbox relay retries publication; audit consumer negatively acknowledges transient failures

### `settlement.receivable.settled` [event]

**Flow:** settlement → audit-service

**Rules:** SET-R04

**Idempotency:** receivable claim and wallet payment_id uniqueness make retry safe

**On failure:** credit failure reverts to scheduled; outbox relay retries publication

### `person-exists-internal` [http]

**Flow:** person-service → products

**Rules:** PRD-R06

**Idempotency:** safe read

### `wallet-credit-internal` [http]

**Flow:** wallet → settlement

**Rules:** WAL-R06, SET-R04

**Idempotency:** payment_id unique per provider

- `POST /api/v1/payments/queued`: queue sandbox transaction command -> PAY-R01, PAY-R15a
- `POST /api/v1/payments/{id}/refunds`: queue full sandbox refund command -> PAY-R15a, PAY-R15b
### `charge.command.transaction` [queue]

**Flow:** charge-service-api → charge-service-command-worker

**Rules:** PAY-R01, PAY-R02, PAY-R15a

**Idempotency:** publish uses command id as message id; execution reuses the payment idempotency key

**On failure:** transient dispatch failures are negatively acknowledged and redelivered by JetStream

### `charge.command.refund` [queue]

**Flow:** charge-service-api → charge-service-command-worker

**Rules:** PAY-R15a, PAY-R15b, PAY-R15c

**Idempotency:** refund idempotency key and unique full-refund persistence make redelivery safe

**On failure:** transient dispatch failures are negatively acknowledged and redelivered by JetStream

### `charge.refund.processed` [event]

**Flow:** payments → audit-service

**Rules:** PAY-R15b

**Idempotency:** refund persistence is unique per provider and payment; audit deduplicates by stream sequence

**On failure:** outbox relay retries publication; audit consumer negatively acknowledges transient failures

- `POST /api/v1/auth/login`: identity login with optional MFA -> IAM-R01, IAM-R02, IAM-R03, IAM-R04
- `POST /api/v1/auth/logout`: session revocation -> IAM-R05
- `POST /api/v1/users`: tenant user creation -> IAM-R06
- `POST /api/v1/users/{id}/status`: user activation/blocking -> IAM-R07
- `POST /api/v1/users/{id}/sessions/revoke`: user session revocation -> IAM-R05
- `POST /api/v1/users/invites`: invite creation -> IAM-R08
- `GET /api/v1/invites/{token}/resolve`: public invite preview -> IAM-R09
- `POST /api/v1/invites/accept`: atomic invite acceptance -> IAM-R09, IAM-R10
- `POST /internal/v1/tokens`: service-to-service token minting -> IAM-R11, IAM-R12
- `GET /internal/v1/grants/check`: wallet account grant check -> IAM-R13
- `POST /api/v1/grants`: account grant creation -> IAM-R13
- `DELETE /api/v1/grants/{id}`: tenant-scoped account grant removal -> IAM-R13
- `POST /api/v1/providers`: provider tenant creation -> TEN-R01
- `GET /internal/v1/providers/by-slug/{slug}`: canonical provider slug resolution -> TEN-R02
- `POST /api/v1/partners`: partner creation -> TEN-R03
- `PATCH /api/v1/partners/{id}/status`: partner status administration -> TEN-R04
- `POST /api/v1/persons`: tenant person creation -> TEN-R05, TEN-R06, TEN-R10
- `GET /api/v1/persons`: tenant person search -> TEN-R07
- `POST /api/v1/persons/relationships`: same-tenant person relationship -> TEN-R08
- `GET /api/v1/persons/{id}/relationships`: bidirectional relationship listing -> TEN-R09
- `POST /api/v1/assets`: equipment asset registration -> EQP-R01
- `POST /api/v1/assets/{id}/status`: asset status update -> EQP-R02
- `POST /api/v1/terminals`: payment terminal registration -> EQP-R03, EQP-R04
- `GET /api/v1/points`: points balance with account provisioning -> BEN-R01
- `POST /api/v1/points`: points ledger posting -> BEN-R02
- `POST /api/v1/plans`: benefit plan creation -> BEN-R03
- `POST /api/v1/marketplace`: marketplace offer upsert -> BEN-R04
- `POST /api/v1/marketplace/consents`: LGPD offer consent recording -> BEN-R05, BEN-R06
- `POST /api/v1/notifications`: sandbox notification creation -> NTF-R01
- `POST /api/v1/notifications/dispatch`: sandbox notification dispatch -> NTF-R04
- `GET /api/v1/audit/events`: tenant audit trail query -> AUD-R03
- `POST /api/v1/settings`: versioned white-label setting upsert -> WHL-R01, WHL-R02
- `POST /api/v1/refs/{kind}`: provider reference creation -> WHL-R03, WHL-R04
- `PATCH /api/v1/refs/{kind}/{id}`: provider reference update -> WHL-R05
- `POST /api/v1/maintenance`: maintenance window scheduling -> WHL-R06
- `POST /api/v1/maintenance/{id}/close`: maintenance window close -> WHL-R07
- `GET /api/v1/platform/status`: aggregate platform health -> EDG-R05
- `GET /api/v1/platform/status/{service}`: per-service platform health -> EDG-R06
- `GET /api/v1/realtime`: tenant-scoped realtime event stream -> EDG-R07
- `GET /pay/{token}`: public no-store checkout page -> EDG-R08
### `provider.provider.created` [event]

**Flow:** tenancy → audit → edge → notification

**Rules:** TEN-R01

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `provider.partner.created` [event]

**Flow:** tenancy → audit → edge → notification

**Rules:** TEN-R03

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `provider.partner.status_changed` [event]

**Flow:** tenancy → audit → edge → notification

**Rules:** TEN-R04

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `person.person.created` [event]

**Flow:** tenancy → audit → edge → notification

**Rules:** TEN-R05, TEN-R06

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `person.relationship.created` [event]

**Flow:** tenancy → audit → edge → notification

**Rules:** TEN-R08

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `equipment.asset.created` [event]

**Flow:** equipment → audit → edge → notification

**Rules:** EQP-R01

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `equipment.asset.status_changed` [event]

**Flow:** equipment → audit → edge → notification

**Rules:** EQP-R02

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `equipment.terminal.created` [event]

**Flow:** equipment → audit → edge → notification

**Rules:** EQP-R03, EQP-R04

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `whitelabel.setting.changed` [event]

**Flow:** whitelabel → audit → edge → notification

**Rules:** WHL-R02

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `whitelabel.ref.created` [event]

**Flow:** whitelabel → audit → edge → notification

**Rules:** WHL-R03

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `whitelabel.maintenance.scheduled` [event]

**Flow:** whitelabel → audit → edge → notification

**Rules:** WHL-R06

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `whitelabel.maintenance.closed` [event]

**Flow:** whitelabel → audit → edge → notification

**Rules:** WHL-R07

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `benefits.points.posted` [event]

**Flow:** benefits → audit → edge

**Rules:** BEN-R02

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `benefits.plan.created` [event]

**Flow:** benefits → audit → edge

**Rules:** BEN-R03

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `benefits.offer.upserted` [event]

**Flow:** benefits → audit → edge

**Rules:** BEN-R04

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `benefits.consent.recorded` [event]

**Flow:** benefits → audit → edge

**Rules:** BEN-R05, BEN-R06

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `notification.notification.created` [event]

**Flow:** notification → audit → edge

**Rules:** NTF-R01

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `notification.notifications.dispatched` [event]

**Flow:** notification → audit → edge

**Rules:** NTF-R04

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `commercial.proposal.created` [event]

**Flow:** commercial → audit → edge

**Rules:** COM-R03

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `commercial.representative.created` [event]

**Flow:** commercial → audit → edge

**Rules:** COM-R01

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `commercial.tariff.created` [event]

**Flow:** commercial → audit → edge

**Rules:** COM-R06

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `commercial.lead.created` [event]

**Flow:** commercial → audit → edge

**Rules:** COM-R08

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `products.contract.created` [event]

**Flow:** products → audit → edge

**Rules:** PRD-R05, PRD-R06

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `charge.capture.recorded` [event]

**Flow:** payments → audit → edge

**Rules:** PAY-R04, PAY-R05

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `charge.payment.status_changed` [event]

**Flow:** payments → audit → edge

**Rules:** PAY-R03

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `debit.recurring.created` [event]

**Flow:** payments → audit → edge

**Rules:** PAY-R10

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `link.link.created` [event]

**Flow:** payments → audit → edge

**Rules:** PAY-R06

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `link.link.revoked` [event]

**Flow:** payments → audit → edge

**Rules:** PAY-R07

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `link.charge.recorded` [event]

**Flow:** payments → audit → edge

**Rules:** PAY-R08, PAY-R09

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `vault.token.created` [event]

**Flow:** payments → audit → edge

**Rules:** PAY-R11, PAY-R12

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `vault.token.revoked` [event]

**Flow:** payments → audit → edge

**Rules:** PAY-R14

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `wallet.account.created` [event]

**Flow:** wallet → audit → edge

**Rules:** WAL-R01

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `wallet.payment.scheduled` [event]

**Flow:** wallet → audit → edge

**Rules:** WAL-R07

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `settlement.receivable.created` [event]

**Flow:** settlement → audit → edge

**Rules:** SET-R01

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `settlement.run.completed` [event]

**Flow:** settlement → audit → edge

**Rules:** SET-R05

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `settlement.anticipation.simulated` [event]

**Flow:** settlement → audit → edge

**Rules:** SET-R08

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery

### `settlement.reconciliation.completed` [event]

**Flow:** settlement → audit → edge

**Rules:** SET-R09

**Idempotency:** audit records stream and sequence exactly once; realtime fan-out is ephemeral

**On failure:** outbox relay retries publication; consumers negatively acknowledge transient failures for redelivery


## Error Handling

**api:** invalid input returns 400; missing tenant resources return 404; invalid transitions and conflicts return 409; unexpected errors return 500 without internals

**service_to_service:** safe reads retry with backoff; writes retry only with idempotency keys; circuit breaker opens after consecutive upstream failures

**background_jobs:** outbox relay retries unpublished rows; consumers use explicit acknowledgements and redelivery for transient failures

**domain_layer:** validation and transition errors use sentinel errors mapped by HTTP adapters; infrastructure errors propagate with context

**command_worker:** malformed commands and permanent domain rejections are acknowledged without retry; transient infrastructure failures are negatively acknowledged for redelivery; idempotent replays are acknowledged without side effects


---
*Generated by `CHECK report` from `plan.yaml` — edit the source, not this file.*

