# Ordinary Cloudflare HTTPS receipt endpoint

This optional Worker records an ordinary authenticated HTTP POST and returns its
run ID, phase, body SHA-256, time and Cloudflare-provided request metadata.
It is not the raw TCP destination for profiles A/B/C. Cloudflare terminates TCP
before the HTTP handler; its receipt cannot show rejected TCP segments, endpoint
TCP acceptance or Iranian DPI decisions. No proxy or forwarding is implemented.
No D1/KV storage or request logging is enabled by this project.

Deploy in your Cloudflare account:

```bash
cd cloudflare/method01-worker
npm install
npx wrangler login
npx wrangler deploy
npx wrangler secret put TEST_TOKEN
```

Set a random secret with at least 32 characters, then make an ordinary HTTPS test:

```bash
read -r -s TEST_TOKEN
curl 'https://YOUR-WORKER.YOUR-SUBDOMAIN.workers.dev/method01' \
  -H "Authorization: Bearer $TEST_TOKEN" \
  -H 'X-Medo-Run-ID: 0123456789abcdef01234567' \
  -H 'X-Medo-Phase: baseline' \
  --data-binary 'controlled connectivity check'
unset TEST_TOKEN
```

Do not use curl verbose tracing with the token. The response contains a
Cloudflare-provided client-IP observation; retain it as network evidence.
Run `npm test` for the receipt contract tests. This Worker is not deployed by
building or running MedoDPI.

References: https://developers.cloudflare.com/workers/configuration/secrets/
and https://developers.cloudflare.com/workers/runtime-apis/request/.
