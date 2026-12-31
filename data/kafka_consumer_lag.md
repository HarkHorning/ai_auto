# Kafka Consumer Lag Spike

## Symptoms
- Event code: `KAFKA_LAG_HIGH`
- Tevent bursts from downstream settlement consumers

## First Checks
- Identify consumer group partition lag and rebalance churn.
- Check downstream DB or ledger dependency saturation causing slow commits.
- Verify no pause/resume flag was left enabled after maintenance.
