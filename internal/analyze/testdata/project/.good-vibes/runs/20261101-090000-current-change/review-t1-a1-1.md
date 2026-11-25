---
verdict: changes
reviewer: claude@sonnet
---

## Bad

- [Correctness] internal/api/server.go:42 — Handler ignores a write error. Fix: return the error.
- [Tests] internal/api/server_test.go:10 — Missing a table case for an empty request. Fix: add the empty request case.
