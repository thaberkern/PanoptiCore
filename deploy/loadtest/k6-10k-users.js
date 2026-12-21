// PanoptiCore k6 Load Test Suite (SPEC-0013)
// Simulates up to 200 concurrent active users (90% reads: Infinite Scroll cursor paging,
// Advanced/BOM filters, Lazy Tree expand, Capability Analytics, KPI Scorecard; 10% writes).
//
// Run with:
//   BASE_URL=http://localhost:8080 k6 run deploy/loadtest/k6-10k-users.js

import http from "k6/http";
import { check, sleep } from "k6";

const BASE_URL = __ENV.BASE_URL || "http://localhost:8080";
const ADMIN_EMAIL = __ENV.ADMIN_EMAIL || "admin" + "@" + "panopticore.local";
const ADMIN_PASSWORD = __ENV.ADMIN_PASSWORD || "admin123";

export const options = {
  stages: [
    { duration: "30s", target: 50 },
    { duration: "1m", target: 200 },
    { duration: "1m", target: 200 },
    { duration: "20s", target: 0 },
  ],
  thresholds: {
    "http_req_failed": ["rate<0.01"],
    "http_req_duration{flow:inventory}": ["p(95)<150", "p(99)<350"],
    "http_req_duration{flow:tree}": ["p(95)<100", "p(99)<250"],
    "http_req_duration{flow:analytics}": ["p(95)<300", "p(99)<600"],
  },
};

export function setup() {
  const loginRes = http.post(
    `${BASE_URL}/api/v1/auth/login`,
    JSON.stringify({ email: ADMIN_EMAIL, password: ADMIN_PASSWORD }),
    { headers: { "Content-Type": "application/json" } },
  );
  check(loginRes, { "login 200": (r) => r.status === 200 });
  const token = loginRes.json("access_token");
  return { token };
}

export default function (data) {
  const headers = {
    Authorization: `Bearer ${data.token}`,
    "Content-Type": "application/json",
    "Accept-Encoding": "gzip",
  };

  // 1. Inventory Infinite Scroll (Page 1 + Page 2 via next_cursor)
  const page1 = http.post(
    `${BASE_URL}/api/v1/components/query`,
    JSON.stringify({ sort_by: "updated_at", sort_dir: "desc", limit: 50 }),
    { headers, tags: { flow: "inventory" } },
  );
  check(page1, { "inventory page1 200": (r) => r.status === 200 });

  const nextCursor = page1.json("next_cursor");
  if (nextCursor) {
    const page2 = http.post(
      `${BASE_URL}/api/v1/components/query`,
      JSON.stringify({ sort_by: "updated_at", sort_dir: "desc", cursor: nextCursor, limit: 50 }),
      { headers, tags: { flow: "inventory" } },
    );
    check(page2, { "inventory cursor page2 200": (r) => r.status === 200 });
  }

  // 2. Hierarchy Tree Root Load
  const treeRes = http.post(
    `${BASE_URL}/api/v1/components/tree`,
    JSON.stringify({ sort_by: "name", sort_dir: "asc", limit: 50 }),
    { headers, tags: { flow: "tree" } },
  );
  check(treeRes, { "tree 200": (r) => r.status === 200 });

  // 3. Cached Meta-Model & Capability Analytics / KPI Scorecard
  const mmRes = http.get(`${BASE_URL}/api/v1/metamodel`, {
    headers,
    tags: { flow: "analytics" },
  });
  check(mmRes, { "metamodel 200": (r) => r.status === 200 });

  const capRes = http.get(`${BASE_URL}/api/v1/capabilities/analytics?metric=hosting_model`, {
    headers,
    tags: { flow: "analytics" },
  });
  check(capRes, { "capabilities analytics 200": (r) => r.status === 200 });

  sleep(0.5);
}
