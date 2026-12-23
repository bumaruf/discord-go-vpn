// Package e2e runs the real shade against a real provisiond, over a real WireGuard tunnel, on a
// throwaway machine: it needs root and rewrites the network. Run it with make e2e (docs/development.md:
// "Testes de ponta a ponta"); its tests carry the e2e build tag, so go test ./... skips them.
package e2e
