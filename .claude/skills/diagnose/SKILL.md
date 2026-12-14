---
name: diagnose
description: Diagnosis loop for bugs and regressions, starting from a failing command and ending in a regression test. Use when something is reported broken, failing or slow.
---

# Diagnose

Redact every secret (`VPN_PANEL_SECRET`, tokens, invite codes, private keys) as `<REDACTED>` in anything you show.

## 1. Build a feedback loop

One command, already run, that goes **red on this bug**: deterministic, fast, runnable without a person. In order of preference:

1. A failing test at the seam that reaches the bug (unit, `httpapi`, `make e2e`).
2. A curl against a local provisiond, or a `govpn` invocation with a fixture.
3. Replaying a captured request, log or `wg show dump`.
4. A throwaway harness: one function call through the bug's path with faked boundaries.
5. A loop of 100 runs for a flaky bug, until the reproduction rate is debuggable.
6. A bisection between a good and a bad release tag.

If no loop is possible, stop and say so: list what you tried and ask the owner for access, a redacted artifact, or permission for temporary instrumentation. No loop, no hypotheses.

## 2. Reproduce and minimise

Confirm it is the owner's symptom, not a nearby one. Cut inputs and steps one at a time until only what is load-bearing remains.

## 3. Hypothesise

3–5 ranked, falsifiable hypotheses: "if X is the cause, changing Y makes it disappear". Show them to the owner; continue with your ranking if they are away.

## 4. Instrument

One variable at a time. Tag every debug log with a unique prefix (`[DEBUG-a4f2]`) so cleanup is one grep.

## 5. Fix with a regression test

Turn the minimised repro into a failing test at a seam that exercises the real bug pattern, watch it fail, fix, watch it pass, rerun the original loop. If no such seam exists, that is a finding: say so in the PR.

## 6. Clean up

- [ ] The original loop no longer reproduces it
- [ ] The regression test passes (or the missing seam is documented)
- [ ] No `[DEBUG-` left
- [ ] The confirmed hypothesis is in the commit or PR message
