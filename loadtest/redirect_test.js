import http from 'k6/http';
import { check } from 'k6';
import { SharedArray } from 'k6/data';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const RATE = parseInt(__ENV.RATE || '2000');   // target requests/second
const HOLD = __ENV.HOLD || '2m';

// Loaded once and shared by all VUs
const codes = new SharedArray('codes', () => JSON.parse(open('./codes.json')));

export const options = {
  scenarios: {
    redirects: {
      executor: 'ramping-arrival-rate',
      startRate: 100,
      timeUnit: '1s',
      preAllocatedVUs: 200,
      maxVUs: 1000,
      stages: [
        { duration: '10s', target: RATE },  // ramp up
        { duration: HOLD, target: RATE },  // hold
        { duration: '5s',  target: 0 },     // ramp down
      ],
    },
  },
  thresholds: {
    http_req_duration: ['p(95)<50'],
    http_req_failed: ['rate<0.01'],
    checks: ['rate>0.99'],
  },
  summaryTrendStats: ['min', 'med', 'avg', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

// Skewed pick: a small set of popular codes gets most of the traffic
function pickCode() {
  const i = Math.floor(codes.length * Math.pow(Math.random(), 3));
  return codes[i];
}

export default function () {
  const res = http.get(`${BASE_URL}/${pickCode()}`, {
    redirects: 0,                      // measure Brevity's redirect, not the destination
    tags: { name: 'redirect' },        // one metric series for all codes
  });
  check(res, {
    'status is 307': (r) => r.status === 307,
  });
}
