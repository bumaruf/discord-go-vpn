//go:build !windows

package console

func Report(text string, failed bool) { printResult(text, failed) }
