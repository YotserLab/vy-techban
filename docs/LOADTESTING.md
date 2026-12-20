# Load & Chaos Testing — loadseed

`cmd/loadseed` gera carga escalonável contra a stack viva **exclusivamente
pela API pública do gateway** (EDG-R09, D20): toda mutação é uma chamada
autenticada com idempotency key única, exercitando outbox, JetStream e
consumidores — exatamente o que um teste de chaos precisa estressar.

## Uso

```bash
make load                          # 1k pagamentos, 16 workers (smoke)
make load TOTAL=100000 WORKERS=32  # 100k
make load TOTAL=1000000 WORKERS=32 # 1M (~9 min no hardware validado)

# ou direto:
go build -o bin/loadseed ./cmd/loadseed
./bin/loadseed -total 10000 -workers 32 -capture-ratio 0.3 -run minha-run
./bin/loadseed -mode queued -total 50000 -workers 32   # caminho JetStream (202)
```

Flags: `-mode sync|queued`, `-capture-ratio` (fração capturada no modo sync),
`-rate` (teto de req/s, 0 = sem limite), `-run` (id do run, compõe as
idempotency keys — reruns com o mesmo id são absorvidos pela idempotência).

Pré-requisito: tenant semeado (`make demo`). Credenciais via `-provider`,
`-email`, `-password` ou env `LOAD_PROVIDER`/`LOAD_EMAIL`/`LOAD_PASSWORD`.

## Medidas validadas (2026-12-16, podman rootless, hardware local)

| modo | workers | throughput | p50 | p99 |
|---|---|---|---|---|
| sync (com captura 30%) | 32 | **~1.900 pagamentos/s** | 12ms | 41ms |
| queued (202 + JetStream) | 32 | **~8.300 comandos/s** | 3ms | 6ms |

## Descoberta de chaos #1 — gargalo do outbox relay

O relay (`pkg/platform/outbox.go`) drena **100 eventos por tick de 2s** —
teto de **~50 eventos/s por serviço**. Ingestão sync a ~1.900/s cresce o
backlog em ~1.850 eventos/s. Implicações para runs grandes:

- 1M de pagamentos ⇒ backlog da ordem de 1M+ eventos ⇒ **horas** para
  drenar no ritmo atual. O backlog drenando *é* o experimento — mas saiba
  que consumidores (audit, notification, settlement) ficam atrasados por
  horas depois do fim da carga.
- Monitorar: `podman exec deploy_postgres_1 psql -U techban -d charge -tAc \
  "select count(*) from outbox_events where published_at is null"`
- Candidatos de otimização (decisão arquitetural separada): intervalo/batch
  configuráveis, publish paralelo dentro do lote, múltiplos drainers com
  SKIP LOCKED.

## Cuidados

- Volume real: 1M de pagamentos ≈ vários GB entre tabelas, outbox e
  mensagens JetStream. Verifique disco antes.
- Limpeza: `make down` + remover volumes do podman devolve o ambiente ao
  zero (`podman volume rm deploy_pgdata deploy_natsdata`).
