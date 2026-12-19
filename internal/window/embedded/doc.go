// Package embedded carries the window's executable in the shade file
// (internal/window). It is its own package so the window, which imports
// internal/window, doesn't carry a copy of itself.
package embedded
