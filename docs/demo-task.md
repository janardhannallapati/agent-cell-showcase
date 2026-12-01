# Demo task: the issue the agent cell gets in the video

Title: **Rate-limit link creation per client**

Goal: stop one client from filling the store. Limit `POST /links` to a token bucket per client IP: burst 5, refilling 1 token a second. Over the limit, answer 429 with a `Retry-After` header (whole seconds, at least 1) and the usual JSON error body. `GET /r/{code}` is not limited.

Design notes:
- Put the limiter in `shorty/ratelimit.go` as a small type with an injectable clock (`now func() time.Time`), so tests never sleep.
- The client key is the host part of `r.RemoteAddr`. Do not trust `X-Forwarded-For` (there is no proxy in front).
- Buckets idle for 10 minutes are removed, so memory stays bounded.
- `Handler(s)` keeps its signature. Add `HandlerWithLimiter(s, l)` for tests and use it from `Handler` with the defaults above.
- Standard library only; no new dependencies.

Done when:
- Tests show: 5 quick creates pass and the 6th gets 429 with `Retry-After`; after the clock moves 1 second, one more passes; two clients have separate buckets; a redirect is never limited; idle buckets are removed.
- `make ci-quick` passes, including `go test -race`.
- The PR carries the label `lane:standard`.
