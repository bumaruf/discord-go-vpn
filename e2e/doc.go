// Package e2e runs the real govpn against a real provisiond, over a real WireGuard tunnel, on a
// throwaway machine: it needs root and rewrites the network. Run it with make e2e (README:
// "Testes de ponta a ponta"); its tests carry the e2e build tag, so go test ./... skips them.
package e2e
