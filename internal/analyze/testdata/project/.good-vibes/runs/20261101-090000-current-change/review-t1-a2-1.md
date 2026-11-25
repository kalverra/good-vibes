---
verdict: changes
reviewer: claude@sonnet
---

## Bad

- [Correctness] internal/api/server.go:55 — Handler ignores a write error when the body is empty. Fix: return the error and add
  a test for the empty body.
