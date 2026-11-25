---
verdict: changes
reviewer: agy@gemini
---

## Findings

- blocker: the retry loop never closes the response body. Fix: defer the close.
- blocker: the retry loop closes the response body only on success. Fix: close it on every path.
