# Packdee Frontend V2

This Nuxt root uses the dependencies installed in the parent frontend. It registers its own routes, styling and presentation components. The only shared project directories are the existing Nitro server and API type contracts.

## Run locally

```sh
cd frontend/v2
NUXT_API_BASE_URL=http://127.0.0.1:8080 ../node_modules/.bin/nuxt dev --host 127.0.0.1 --port 5175
```

Use an isolated development backend, database and workspace when exercising mutations or enabling automations.

## Verification

```sh
node scripts/isolation.mjs
../node_modules/.bin/nuxt typecheck
../node_modules/.bin/nuxt build --preset aws-lambda
node scripts/smoke.mjs
../node_modules/.bin/nuxt build
```

The smoke test invokes the built Nitro handlers in-process against synthetic upstream responses. It checks login, missing sessions, workspace changes, membership rejection, tenant headers and forwarding a write-permission error. The regular build restores the Node server output after the test build.

Implemented routes cover email login, workspace overview and switching, products and per-warehouse stock, warehouses, orders and receipt printing, Meta Page management and connection entry points, ordered reply sets, automation, team settings and notification preferences.

Browser acceptance remains open. This environment rejected attempts to listen on localhost, and direct headless Chrome startup aborted. No browser screenshots were captured. Workflow parity remains open for chat, leads, ads and analytics, billing, onboarding, embedded WhatsApp signup and OAuth callback screens. The implemented routes also need browser and integration verification for media uploads, order receipt reconciliation, stock updates and automation delivery.
