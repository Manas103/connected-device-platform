# Connected Device Platform with Scoped OAuth and Signed Commands

A small version of a fleet API: third-party applications get scoped OAuth 2.0
bearer tokens from a Ruby on Rails backend, a React and Webpack console shows
which application holds which scope and why, and every command the backend
issues to a device travels inside an envelope signed with that device's own
key, carrying a counter and an expiry, verified by an independently built Go
agent that never talks to Rails. Every number below was measured on this
machine, not targeted: the 0-of-4,000 result is the actual output of a real
HTTP benchmark against a real running agent, included verbatim in `docs/`.

**Extended (Oct. 2026) with signed outbound webhook delivery**: a Go
dispatcher backed by Postgres (system of record) and Redis (retry
schedule) signs every outbound event with a timestamped HMAC-SHA256
header compared in constant time, retries a failing delivery on
exponential backoff into a dead-letter queue, and a React replay console
shows any event's full attempt history and can resend it. The numbers
below for this extension are measured the same way as the rest of this
repo: real HTTP to a real running merchant endpoint, real Postgres, real
Redis, raw output in `docs/`.

## Why this exists

This is a miniature of the device-authentication and command-signing pattern
Tesla's own published tools describe: a scoped OAuth layer in front of a
developer-facing Fleet API, and a signed command path to the vehicle where a
per-device enrolled key, not the OAuth token, is what actually authorizes an
action. The project asks a narrow, checkable question: can a token that is
merely valid ever get an unsigned or forged command past the device, and can
an attacker who has no key ever get anything past it either.

**The webhook extension exists because Stripe documents its outbound event
delivery mechanism in public, exact detail**: the `Stripe-Signature`
header's `t=`/`v1=` shape, HMAC-SHA256 over the timestamp concatenated with
the raw payload, a 5-minute tolerance window, at-least-once delivery with
exponential backoff, and an explicit statement that event ordering is not
guaranteed so consumers should dedupe on event id rather than trust
arrival order. Building to that published spec, rather than inventing a
scheme, makes every claim below checkable against the real thing.

## What this is, and is not

- **A client-credentials grant, not the full OAuth 2.0 authorization-code
  flow.** There is no user-facing consent screen and no refresh tokens; scopes
  are requested and issued directly against a client id and secret, which is
  enough to test the thing this project is actually about (scope enforcement
  and revocation), not enough to be a spec-complete OAuth server.
- **A signed envelope, not a real vehicle radio link.** The Go agent is a
  plain HTTP service standing in for a device's connectivity module. There is
  no BLE, no cellular modem, and no real Vehicle Command Protocol handshake.
- **A correctness and security-boundary project, not a scale project.** The
  4,000-envelope benchmark measures whether the agent's decision is ever
  wrong, not how many envelopes per second it can process.
- **Two independently-run services, not a fully wired production system.**
  The Rails backend and the Go agent never call each other directly in this
  repo; they are proven compatible by feeding a real Rails-issued envelope to
  the Go agent over HTTP (`scripts/interop_smoke_test.sh`, output in
  `docs/interop_smoke_test_output.txt`), the same way a real backend would
  relay a signed command out to a real device over an untrusted network.
- **The delivery benchmark's wall-clock backoff is simulated, the HTTP and
  storage are not.** 250,000 events is more retries than this machine
  should spend real minutes sleeping through exponential backoff for; the
  dispatcher's `Clock` is a logical clock the benchmark advances directly
  to the next due retry instead of sleeping (see `internal/webhook/clock.go`).
  Every delivery attempt is still a real HTTP POST to a real `httptest`
  server, and every attempt, delivery and dead letter is still a real row
  in a real local Postgres database.
- **The injected endpoint failure is a dropped response, not a rejected
  request.** `MerchantEndpoint` applies the event's side effect and then,
  for the configured failure fraction, hijacks the connection and closes it
  without writing anything back. That is what makes the dedup measurement
  real: the dispatcher retries believing the delivery failed, while the
  side effect already happened on an earlier attempt.
- **Expired and replayed are the same check, on purpose.** Stripe's own
  signature scheme has no per-delivery nonce; a timestamp outside the
  5-minute tolerance is rejected whether it is late because of an honest
  delay or because an attacker captured and resent it later. True replay
  protection is the receiver's event-id dedup, measured separately.
- **Machine and toolchain.** WSL2 Ubuntu 22.04 on Windows 11, 8 physical / 16
  logical cores. Ruby 3.0.2 with Rails 7.1.6 and PostgreSQL 14.24. Go 1.23.4.
  Node.js 20.20.2 with Webpack 5.110.1 and Vitest 4.1.11 for the console.
  RSpec 6.1.5 for the backend. PostgreSQL 14.24 and Redis 6.0.16 (native WSL2
  services, not containers) back the webhook extension. All numbers below
  are single-run, cold to warm process measurements on this machine; no GPU
  is involved anywhere in this project.

## Architecture

```
connected-device-platform/
  app/
    models/
      application.rb        # third-party app: client_id/secret, BCrypt digest
      access_token.rb        # scoped bearer token, SHA-256 digest at rest
      device.rb               # per-device key, monotonic counter, envelope signer
      audit_log.rb            # append-only record behind the console
    controllers/
      tokens_controller.rb        # POST /oauth/token (client-credentials grant)
      applications_controller.rb  # register a third-party app
      devices_controller.rb       # enroll a device
      commands_controller.rb      # POST /devices/:id/commands, scope-gated
      console_controller.rb       # read-only JSON for the React console
  db/migrate/                     # applications, access_tokens, devices, audit_logs
  console/                        # React + Webpack scope/audit-trail console
    src/ScopeAuditConsole.jsx
    webpack.config.js
  device-agent/                   # independent Go module, the device side
    internal/agent/
      envelope.go                # canonical message format, HMAC-SHA256 signing
      verifier.go                 # fast path: per-device high-water-mark counter
      reference.go                 # independent slow path: full accepted-set history
      server.go                    # POST /agent/envelope over real HTTP
    internal/attack/
      corpus.go                    # builds the 4,000-envelope adversarial corpus
    cmd/agent/main.go              # standalone device agent binary
    cmd/attackbench/main.go        # the benchmark behind the resume claim
  docs/                           # raw output from every run below
  scripts/interop_smoke_test.sh  # Rails issues a real envelope, Go agent verifies it
  webhook-delivery/               # independent Go module, the webhook side
    internal/webhook/
      signature.go                # Sign/Verify: Stripe-Signature shape, constant-time compare
      backoff.go                   # exponential backoff schedule, MaxAttempts before dead-letter
      clock.go                      # Clock interface: RealClock vs. the benchmark's LogicalClock
      store.go                       # Postgres: events, attempts, delivered, dead_letters
      consumer.go                     # MerchantEndpoint: verifies, dedupes, injects failure
      dispatcher.go                    # Redis-scheduled retries, real HTTP delivery attempts
    cmd/dispatcher/main.go          # the long-running production shape (real wall clock)
    cmd/deliverybench/main.go        # the 250,000-event eventual-delivery benchmark
    cmd/forgerybench/main.go          # the 4,000-delivery forged/expired/replayed benchmark
    cmd/replayapi/main.go              # JSON API behind the React replay console
  console/
    src/WebhookReplayConsole.jsx    # event list, attempt history, resend
```

**Why two independent implementations of the anti-replay check.** `Verifier`
tracks only the highest counter accepted per device, an O(1) check.
`ReferenceVerifier` is a second, deliberately naive implementation that keeps
every accepted counter in a set and rejects membership or non-maximality. A
250-trial randomized differential test (`internal/agent/verifier_test.go`)
feeds both implementations the same random counter sequences and asserts
their decisions always agree. This is the project's reference-oracle layer:
if the fast path ever developed an off-by-one, the naive path would not share
the same bug by construction.

**Why the signature check happens before the lock.** `Verifier.Verify` checks
the device's key and signature before ever taking the per-device mutex. A
flood of forged envelopes for one real device therefore cannot itself become
a way to serialize every legitimate request to that device; the cost of
rejecting garbage is paid without contention.

**Why the OAuth token and the device signature are two independent checks.**
A bearer token proves an application is allowed to ask this device class to
do something; the device signature proves the specific command actually came
from a party holding that device's key. Neither one substitutes for the
other: a stolen bearer token cannot forge a signature, and a forged envelope
without a valid scope never gets built in the first place. This is checked
directly in `spec/requests/oauth_flow_spec.rb` (a `device:read`-scoped token
gets a 403 on the command endpoint, not a signed envelope).

**Why the console is read-only.** `ConsoleController` has no write actions.
It exists to answer "what can this application currently do and how did it
get that", which is the honest shape of an audit surface: something you look
at, not something you use to grant yourself more access.

**Why the webhook replay console's one write action re-enqueues instead of
replaying client-side.** `POST /webhooks/events/:id/resend` clears the
event's terminal state in Postgres and re-enqueues it in Redis for a fresh
delivery attempt through the same dispatcher path every other delivery
takes, rather than the console constructing and sending its own HTTP
request. A merchant resending a webhook should get the exact same signing,
retry and dedup guarantees as the original send, not a special case.

**Why `Dispatcher.Attempt` increments the attempt counter in Redis before
making the HTTP call.** The counter has to survive the attempt regardless
of whether the call times out, panics, or the process is killed mid-flight;
incrementing first and persisting the Postgres attempt record after means a
crash can at worst double-count an attempt, never lose one, which is the
safer direction to be wrong in for a retry budget.

**Why `MerchantEndpoint` locks around both the failure-rate coin flip and
the side-effect map.** The benchmark drives it with up to 64 concurrent
goroutines; without the lock, two concurrent deliveries for the same event
id could both observe `sideEffects[id] == 0` and both apply the side
effect, which would make the dedup measurement meaningless under real
concurrency instead of merely sequential.

## Validation

- **RSpec, 19 examples, 0 failures**, covering token issuance and digesting,
  scope validation, revocation and expiry, envelope signing and the
  monotonic counter, and the full request-level OAuth and command flow
  including the 401/403 boundary. Full output: `docs/rspec_output.txt`.
- **Go tests, 10 cases, `-race` clean**, covering every reject reason
  individually, a 200-goroutine concurrent-identical-envelope race (exactly
  one must be accepted), and the 250-trial differential fuzz test against the
  independent reference verifier. Full output: `docs/go_test_output.txt`.
- **Vitest, 3 cases**, covering the console's scope table, the audit-trail
  drill-down, and a network-failure path that surfaces an error instead of
  silently rendering nothing. Full output: `docs/vitest_output.txt`.
- **Cross-language interop smoke test**, `scripts/interop_smoke_test.sh`:
  boots the real Rails server, registers a real application, issues a real
  scoped token, enrolls a real device, has Rails sign a real command envelope
  for it, stops Rails, starts the independently-built Go agent with that
  device's key, and posts the exact envelope Rails produced. Output:
  `docs/interop_smoke_test_output.txt`.
- **Production Webpack build**, `npx webpack --mode production`, compiles
  cleanly to a single 191 KiB bundle. Full output: `docs/webpack_build_output.txt`.
- **Go tests (webhook-delivery), 16 cases, `-race` clean**: the signature
  scheme's accept/reject matrix including the exact-boundary case, the
  dispatcher's retry-then-succeed and always-fails-into-dead-letter paths
  against a real local Postgres and Redis (these integration tests skip,
  not fail, if either is unreachable), and the merchant endpoint's dedup
  and signature-rejection behavior. Full output:
  `webhook-delivery/docs/go_test_output.txt`.
- **`deliverybench` and `forgerybench`** are themselves the end-to-end
  validation for the two webhook claims: real HTTP to a real server,
  counted directly, not sampled. Full output:
  `webhook-delivery/docs/delivery_benchmark_output.txt` and
  `webhook-delivery/docs/forgery_benchmark_output.txt`.
- **Console Vitest, 7 cases** (3 original + 4 new): the webhook console's
  event list, attempt history, resend action, and fetch-failure path.

## Findings

**A shadowed method name silently broke every OAuth request spec.** The
first version of `spec/requests/oauth_flow_spec.rb` used `let(:app)` to hold
the registered `Application` record. Every request in the file failed with
`NoMethodError: undefined method 'call' for #<Application ...>`, from deep
inside `rack-test`. The wrong hypothesis was a routing or CORS problem, since
the stack trace pointed at `process_request`. The measurement that
discriminated it: the same failure appeared on the very first, simplest POST
in the file, before CORS or routing could plausibly matter, which meant the
Rack app object itself was wrong. The actual cause is that RSpec request
specs already define an `#app` method returning the Rails application under
test; a `let(:app)` in the same example group silently overrides it, so
`post`/`get` tried to call `.call` on an `Application` *model* instance
instead of the Rack app. Renamed the local helper to `client_app`
everywhere. Fixed in the version of the spec in this repo.

**Rails and the Go agent disagreed about every envelope, because of a key
encoding mismatch invisible to either side's own tests.** `Device#secret_key`
is a hex string (`SecureRandom.hex(32)`), and the Go agent's key file is
explicitly documented as hex too. The first version of `Device.sign` passed
that hex *string* directly to `OpenSSL::HMAC.hexdigest` as the key, using its
64 ASCII bytes as the key material. The Go side, correctly, calls
`hex.DecodeString` on the same value before using it, giving 32 raw bytes.
Every Rails-only RSpec example passed, because Rails was internally
consistent with itself: `Device.sign` and `Device.build_envelope!` used the
same (wrong) convention on both sides of every in-process test. The bug was
invisible until an envelope crossed the language boundary for real. The
smoke test in `scripts/interop_smoke_test.sh` was written for exactly this
reason, and it caught the mismatch on the first run: a real Rails-issued
envelope came back `{"accepted":false,"reason":"invalid_signature"}` from
the Go agent. The fix was one line, `raw_key = [secret_key].pack("H*")`
before signing, decoding the hex the same way Go does. After the fix, the
same smoke test shows first delivery accepted and an exact replay of the
identical envelope correctly rejected as `replayed_or_stale_counter`. This is
the strongest argument in this repo for testing across the process boundary,
not just within each language's own suite.

**The first full-scale delivery run enqueued 250,000 events one row at a
time and did not finish in a reasonable amount of time.** The wrong
hypothesis was that the dispatcher's retry logic itself was slow. The
measurement that discriminated it: `ps` showed the enqueue loop still
running, before a single delivery attempt had been made, consuming almost
no CPU, which meant the bottleneck was round-trip latency, not computation.
The root cause was `Store.InsertEvent` and `Dispatcher.Enqueue` each
issuing one Postgres `INSERT` and one Redis `ZADD` per event, 250,000 round
trips each to services on the same machine. The fix was `InsertEventsBatch`
(one multi-row `INSERT` per 2,000 events) and `EnqueueBatch` (one pipelined
`ZADD` per batch): enqueueing 250,000 events dropped from not finishing to
1.86 seconds (`webhook-delivery/docs/delivery_benchmark_output.txt`). Delivery attempts
themselves are still one HTTP call and one Postgres insert each, which is
real per-attempt work the batching does not apply to, and is reflected in
the run's 5m19s total wall time.

## Measured results

Machine: WSL2 Ubuntu 22.04 on Windows 11, 8 physical / 16 logical cores, Go
1.23.4, Ruby 3.0.2 / Rails 7.1.6, Node.js 20.20.2. All figures below are from
the raw output files in `docs/`; nothing here was tuned to hit a number.

**The claim this project exists to defend:** the Go device agent accepted
**0 of 4,000** replayed, expired and forged envelopes, delivered over real
HTTP to a real running agent process on a loopback, OS-assigned port.

| Attack class | Accepted / Total |
|---|---|
| Replayed (exact resend of an already-accepted envelope) | 0 / 1,333 |
| Expired (valid signature and counter, expiry in the past) | 0 / 1,333 |
| Forged (wrong key, tampered command, or tampered counter) | 0 / 1,334 |
| **Total adversarial** | **0 / 4,000** |
| Legitimate envelopes (positive control) | 100 / 100 |

The positive control matters as much as the zero: an agent that rejected
everything would trivially score 0 of 4,000 without discriminating anything.
100 of 100 genuinely valid, strictly-increasing-counter envelopes were
accepted in the same run, from the same corpus generator, against the same
running agent. Full run: `docs/attack_benchmark_output.txt` (4,100 requests
in 533 ms on loopback).

This does not measure throughput under load or behavior with clock skew
between backend and device; both are out of scope here (see Limitations).

**The webhook extension's two claims**, Go 1.23.4, PostgreSQL 14.24, Redis
6.0.16, all native WSL2 services on this machine:

| Delivery benchmark (`deliverybench`) | |
|---|---|
| Events enqueued | 250,000 |
| **Eventually delivered** | **250,000 / 250,000** |
| Moved to the dead-letter queue | 0 |
| Genuinely redelivered (received more than once) | 75,153 of 250,000 (30.1%) |
| Duplicate side effects on those redeliveries | **0** |
| Injected per-attempt endpoint failure rate | 30% |
| Wall time (logical clock; see Findings) | 5m18.6s |

| Forgery/replay rejection benchmark (`forgerybench`) | |
|---|---|
| Forged, expired or replayed deliveries | 4,000 |
| **Accepted outside the 5-minute tolerance** | **0 / 4,000** |
| Legitimate deliveries (positive control) | 100 / 100 |
| Wall time | 563ms (4,100 requests, real HTTP) |

The 75,153 redelivered figure is what makes the 0-duplicate-side-effects
result non-vacuous: three in ten events were genuinely delivered more than
once by this run's own dispatcher, over real HTTP, and the merchant
endpoint's dedup guard held on every one of them. Full output:
`webhook-delivery/docs/delivery_benchmark_output.txt` and
`webhook-delivery/docs/forgery_benchmark_output.txt`.

## Building and running

Backend (requires Ruby 3.0+, PostgreSQL reachable locally):

```
bundle install
bin/rails db:create db:migrate
bin/rails server -p 3000
```

Backend tests:

```
bundle exec rspec
```

Device agent (requires Go 1.21+):

```
cd device-agent
go build ./...
go vet ./...
go test ./... -v -race
go run ./cmd/attackbench           # the 4,000-envelope benchmark
go run ./cmd/agent -addr :8080 -keys keys.json   # standalone service
```

Console (requires Node 18+):

```
cd console
npm install
npm run start      # webpack-dev-server on :5173, proxies /oauth,/console,/devices,/applications and
                   # (new) /webhooks to :3000 and :4100 respectively
npm test           # vitest
npm run build      # production bundle to console/dist
```

Cross-language interop check (requires both the Rails and Go toolchains, and
a free loopback port; the script binds and kills only the processes it
starts):

```
bash scripts/interop_smoke_test.sh
```

Webhook delivery (requires Go 1.21+, a local PostgreSQL reachable at the
DSN in each command's `-db-dsn` flag, and a local Redis):

```
cd webhook-delivery
go build ./...
go vet ./...
go test ./... -v -race    # skips Postgres/Redis-backed tests cleanly if either is unreachable
go run ./cmd/forgerybench                                   # the 4,000-delivery benchmark
go run ./cmd/deliverybench -events 250000                   # the 250,000-event benchmark
go run ./cmd/dispatcher -secret <shared-secret>              # the long-running production shape
go run ./cmd/replayapi                                        # JSON API for the replay console, :4100
```

## Limitations

- Client-credentials grant only; no authorization-code flow, no refresh
  tokens, no per-user consent.
- The Go agent and the Rails backend are proven compatible by the smoke test
  in this repo, not wired together as one running system; a real deployment
  would need the backend to actually deliver the envelope to the device over
  a network it does not control, which this project does not attempt to
  simulate (no packet loss, no reordering, no clock skew between the two
  sides).
- No TLS anywhere; both services are plain HTTP, appropriate for a local
  correctness project and not for anything resembling production.
- The Dockerfile Rails generated for this app was not built or run this
  session (Docker Desktop's WSL2 integration is not enabled in this
  environment); it is included as-is and untested.
- Rate limiting, replay-window tuning under real clock drift, and key
  rotation are all out of scope; the anti-replay design assumes the
  backend's counter and the device's high-water mark never need to be
  reconciled after a device is offline for longer than an envelope's TTL.
- `cmd/dispatcher` and `cmd/replayapi` are the production shape of this
  extension but were exercised in this session only through `go build`/
  `go vet`, not as long-running processes; `deliverybench` and
  `forgerybench` exercise the same `Dispatcher`, `MerchantEndpoint` and
  `Verify` code paths directly, over real HTTP, which is where every
  measured number above actually comes from.
- The delivery benchmark's 250,000 events are enqueued with a shared
  secret and a single merchant endpoint, not per-merchant secrets or
  multiple registered endpoints; the correctness property under test is
  the retry/dedup mechanism, not multi-tenant routing.
- No TLS on the webhook side either, for the same reason as the rest of
  this repo: a local correctness project, not a production deployment.
