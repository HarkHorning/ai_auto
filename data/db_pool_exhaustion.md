# Database Connection Pool Exhaustion

## Symptoms
- Event code: `DB_POOL_EXHAUSTED`
- Elevated p99 latency on payments or ledger APIs
- `remaining connection slots are reserved` or pool wait timeouts

## First Checks
- Inspect active connections and idle-in-transaction locks in read-only monitoring.
- Check for recent connection-pool config drift or retry storms after a deploy.
- Confirm whether read replicas are healthy before draining traffic.
