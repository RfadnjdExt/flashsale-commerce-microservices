// 5.000 user berebut 100 stok; kedatangan disebar dalam 5 detik.
// Butuh endpoint checkout & warm-up (tahap 2); sebelum itu test ini akan GAGAL.
import http from 'k6/http';
import exec from 'k6/execution';
import { sleep } from 'k6';
import { Counter, Rate } from 'k6/metrics';

const BASE = __ENV.BASE_URL || 'http://localhost:8080';
const SALE = '22222222-2222-2222-2222-222222222222';
const accepted = new Counter('orders_accepted');
const unexpected = new Rate('unexpected_responses');

http.setResponseCallback(http.expectedStatuses({ min: 200, max: 299 }, 409));

export const options = {
  scenarios: {
    spike: { executor: 'per-vu-iterations', vus: 5000, iterations: 1, maxDuration: '60s' },
  },
  thresholds: {
    orders_accepted: ['count==100'],
    unexpected_responses: ['rate==0'],
    'http_req_duration{name:checkout}': ['p(95)<500', 'p(99)<1000'],
  },
};

export function setup() {
  const res = http.post(`${BASE}/api/v1/flash-sales/${SALE}/warmup`, null, {
    headers: { 'X-Admin-Token': __ENV.ADMIN_TOKEN || 'dev-admin-token' },
  });
  if (res.status !== 200) exec.test.abort(`warm-up gagal: HTTP ${res.status}`);
}

export default function () {
  sleep(Math.random() * 5);
  const user = `user-${exec.vu.idInTest}`;
  const res = http.post(`${BASE}/api/v1/checkout`, JSON.stringify({ flash_sale_id: SALE, quantity: 1 }), {
    headers: { 'Content-Type': 'application/json', 'X-User-ID': user, 'Idempotency-Key': `${user}-${SALE}` },
    tags: { name: 'checkout' },
  });
  if (res.status === 202) accepted.add(1);
  unexpected.add(res.status !== 202 && res.status !== 409);
}
