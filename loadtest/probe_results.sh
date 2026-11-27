for f in loadtest/results/probe/probe_*.json; do
  echo "$f"
  jq -r '[
    "reqs: \(.metrics.http_reqs.count)",
    "rps: \(.metrics.http_reqs.rate | floor)",
    "p50: \(.metrics.http_req_duration.med | . * 100 | floor / 100)",
    "p95: \(.metrics.http_req_duration["p(95)"] | . * 100 | floor / 100)",
    "p99: \(.metrics.http_req_duration["p(99)"] | . * 100 | floor / 100)",
    "failed: \(.metrics.http_req_failed.value)",
    "dropped: \(.metrics.dropped_iterations.count // 0)"
  ] | join("  |  ")' "$f"
done
