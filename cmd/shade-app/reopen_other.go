//go:build app && !linux && !windows

package main

import "errors"

func (reopener) Reopen(bool, []string) error { return errors.ErrUnsupported }

func awaitPrevious() {}
