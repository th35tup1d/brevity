#!/usr/bin/env bash
# Usage: ./loadtest/verify_counts.sh <before_count> <results_json>
# Run it after the load test has finished and the pipeline has drained.

BEFORE="$1"
RESULT="$2"

if [ -z "$BEFORE" ] || [ -z "$RESULT" ]; then
  echo "usage: $0 <before_count> <results_json>"
  exit 1
fi

SENT=$(jq '.metrics.http_reqs.count' "$RESULT")
AFTER=$(docker compose exec -T postgres psql -U postgres -d brevity -tAc \
  "SELECT count(*) FROM click_events;" | tr -d '[:space:]')
RECORDED=$((AFTER - BEFORE))
DIFF=$((SENT - RECORDED))

echo "sent (k6 http_reqs):  $SENT"
echo "recorded (AFTER-BEFORE): $RECORDED   (before=$BEFORE, after=$AFTER)"
if [ "$DIFF" -eq 0 ]; then
  echo "RESULT: match, no events lost"
elif [ "$DIFF" -gt 0 ]; then
  echo "RESULT: $DIFF events MISSING (sent > recorded)"
else
  echo "RESULT: $((-DIFF)) EXTRA events (recorded > sent), possible duplicates or other traffic"
fi
