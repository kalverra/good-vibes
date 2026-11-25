---
verdict: changes
reviewer: claude@sonnet
---

## Bad

- [Correctness] internal/api/handler.go:7 — Handler ignores a write error on the admin path. Fix: return the error.
