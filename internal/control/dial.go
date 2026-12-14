package control

// dialFirst reaches the first of names that answers, the current name before
// the ones from before the rename (docs/legacy.md); failing, it reports the
// current name's error.
func dialFirst(names []string, dial func(string) (*Conn, error)) (*Conn, error) {
	var first error
	for _, name := range names {
		conn, err := dial(name)
		if err == nil {
			return conn, nil
		}
		if first == nil {
			first = err
		}
	}
	return nil, first
}
