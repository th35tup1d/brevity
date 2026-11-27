#!/usr/bin/env bash
mkdir -p loadtest/results/probe

for RATE in 500 1000 2000 4000; do
  echo "=== Probing $RATE req/s ==="
  docker run --rm -i --network=host \
    --user "$(id -u):$(id -g)" \
    -v "$PWD/loadtest:/loadtest" \
    -e RATE=$RATE -e DURATION=30s -e BASE_URL=http://localhost:8080 \
    grafana/k6 run \
    --summary-export=/loadtest/results/probe/probe_${RATE}.json \
    /loadtest/probe.js > /dev/null

  ./loadtest/wait_for_drain.sh    # let Kafka and Postgres settle before the next step
done
