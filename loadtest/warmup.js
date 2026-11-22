import http from 'k6/http';
import { check } from 'k6';
import { SharedArray } from 'k6/data';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const RATE = parseInt(__ENV.RATE || '200');
const DURATION = __ENV.DURATION || '15s';

const codes = new SharedArray('codes', () => JSON.parse(open('./codes.json')));

export const options = {
  scenarios: {
    warmup: {
      executor: 'constant-arrival-rate',
      rate: RATE,
      timeUnit: '1s',
      duration: DURATION,
      preAllocatedVUs: 50,
      maxVUs: 200,
    },
  },
};

// Same skewed pick as the main script, so the warm-up touches the same hot keys
function pickCode() {
  return codes[Math.floor(codes.length * Math.pow(Math.random(), 3))];
}

export default function () {
  const res = http.get(`${BASE_URL}/${pickCode()}`, {
    redirects: 0,
    tags: { name: 'redirect' },
  });
  check(res, { 'status is 307': (r) => r.status === 307 });
}
