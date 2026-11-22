#!/usr/bin/env bash
# Waits until Kafka consumer lag is 0 and click_events stops growing.

while true; do
  out=$(docker exec brevity-kafka kafka-consumer-groups \
    --bootstrap-server localhost:9092 --describe --group brevity-analytics-group 2>&1)
  lag=$(echo "$out" | awk '
    $1=="GROUP" {for(i=1;i<=NF;i++) if($i=="LAG") c=i; next}
    c && $c ~ /^[0-9]+$/ {sum+=$c; n++}
    END {if (n>0) print sum; else print "unknown"}')
  echo "total lag: $lag"
  [ "$lag" = "unknown" ] && echo "$out" | head -5
  [ "$lag" = "0" ] && break
  sleep 2
done

echo "Lag is 0. Waiting for click_events count to stabilize..."
prev=-1
while true; do
  cur=$(docker compose exec -T postgres psql -U postgres -d brevity -tAc "SELECT count(*) FROM click_events;" | tr -d '[:space:]')
  echo "rows: $cur"
  [ "$cur" = "$prev" ] && break
  prev=$cur
  sleep 3
done
echo "Drained. Final row count: $cur"
