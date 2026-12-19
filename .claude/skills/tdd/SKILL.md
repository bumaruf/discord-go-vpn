---
name: tdd
description: Test-driven development at agreed seams, red before green. Use whenever building a feature or fixing a bug in this repo; implement drives it.
---

# Test-Driven Development

TDD is the red → green loop. Every section applies on every cycle.

Read `docs/glossary.md` so test names match the domain language.

## What a good test is

Tests verify behaviour through public interfaces, not implementation details. A good test reads like a specification ("a lease lost for good ends the session like a drop") and survives refactors. See [tests.md](tests.md) and [mocking.md](mocking.md) (examples are TypeScript; the rules hold for Go).

## Seams: where tests go

A **seam** is the public boundary you observe behaviour at. Test only at seams agreed in the spec or ticket; if none were agreed, propose them with a one-line note on what each catches and misses, and confirm before writing tests.

Seams this repo already has, and their fakes:

- Client: `supervisor` with a `transport.Transport`; `profile` against `profile/profiletest`; `apiclient` against an `httptest` server; `service.Run` over its control socket; `internal/desktop` (the app without Wails); `mobile` (the Android API).
- provisiond: `httpapi.New` with the fakes in `wireguardtest`, `authtest`, `accounttest`, `roomstest`, `mailtest`; Mongo through the integration tests.
- Go ↔ TypeScript: the fixtures in `testdata/contracts/`.
- End to end: `make e2e`, the real client against a real provisiond.

## Anti-patterns

- **Implementation-coupled**: mocks internal collaborators, tests unexported helpers, or verifies through a side channel. It breaks on a refactor that kept behaviour.
- **Tautological**: the expected value is recomputed the way the code computes it. Take it from an independent source: a literal, a worked example, the spec.
- **Mock drift**: a fake answers what the real dependency never would. Take fake behaviour from the real one: a recorded response, the docs, a contract fixture.
- **Horizontal slicing**: all tests first, then all code. Work in vertical slices: one test, one implementation, repeat.
- **Untested platform code**: a `_windows.go` or Android path with no test that runs anywhere. Put the logic behind an untagged seam and test it there; `GOOS=windows go vet` is not a test.

## Rules of the loop

- **Red before green.** Write the failing test, run it, see it fail for the right reason, then write just enough code to pass.
- **One slice at a time.** One seam, one test, one minimal implementation per cycle.
- **Refactor in review,** not inside the loop.
- A bug fix starts with a test that reproduces the bug (see `diagnose`).
