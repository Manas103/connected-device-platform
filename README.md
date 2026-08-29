# Connected Device Platform with Scoped OAuth and Signed Commands

A small version of a fleet API: third-party applications get scoped OAuth 2.0
bearer tokens from a Ruby on Rails backend, a React and Webpack console shows
which application holds which scope and why, and every command the backend
issues to a device travels inside an envelope signed with that device's own
key, carrying a counter and an expiry, verified by an independently built Go
agent that never talks to Rails. Every number below was measured on this
machine, not targeted: the 0-of-4,000 result is the actual output of a real
HTTP benchmark against a real running agent, included verbatim in `docs/`.

## Why this exists

This is a miniature of the device-authentication and command-signing pattern
Tesla's own published tools describe: a scoped OAuth layer in front of a
developer-facing Fleet API, and a signed command path to the vehicle where a
per-device enrolled key, not the OAuth token, is what actually authorizes an
action. The project asks a narrow, checkable question: can a token that is
merely valid ever get an unsigned or forged command past the device, and can
an attacker who has no key ever get anything past it either.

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
- **Machine and toolchain.** WSL2 Ubuntu 22.04 on Windows 11, 8 physical / 16
  logical cores. Ruby 3.0.2 with Rails 7.1.6 and PostgreSQL 14.24. Go 1.23.4.
  Node.js 20.20.2 with Webpack 5.110.1 and Vitest 4.1.11 for the console.
  RSpec 6.1.5 for the backend. All numbers below are single-run, cold to warm
  process measurements on this machine; no GPU is involved anywhere in this
  project.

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
npm run start      # webpack-dev-server on :5173, proxies /oauth,/console,/devices,/applications to :3000
npm test           # vitest
npm run build      # production bundle to console/dist
```

Cross-language interop check (requires both the Rails and Go toolchains, and
a free loopback port; the script binds and kills only the processes it
starts):

```
bash scripts/interop_smoke_test.sh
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
