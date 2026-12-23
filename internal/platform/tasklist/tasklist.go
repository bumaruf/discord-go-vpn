// Package tasklist finds running processes on Windows by image name.
package tasklist

import (
	"encoding/csv"
	"io"
	"os/exec"
	"slices"
	"strings"
)

// Running reports whether a process with one of names runs.
func Running(names ...string) bool {
	running, err := Find(names...)
	return err == nil && running
}

// Find is Running, or why the processes couldn't be listed. A single
// /FI IMAGENAME filter matches only one name, so it lists every process.
func Find(names ...string) (bool, error) {
	out, err := exec.Command("tasklist", "/FO", "CSV", "/NH").Output()
	if err != nil {
		return false, err
	}
	return has(string(out), names), nil
}

// has reports whether the output of "tasklist /FO CSV /NH" lists a process
// with one of names.
func has(output string, names []string) bool {
	r := csv.NewReader(strings.NewReader(output))
	r.FieldsPerRecord = -1
	for {
		record, err := r.Read()
		if err == io.EOF {
			return false
		}
		if err != nil || len(record) == 0 {
			continue
		}
		// Windows image names are case-insensitive, as taskkill /IM matches them.
		if slices.ContainsFunc(names, func(name string) bool {
			return strings.EqualFold(record[0], name)
		}) {
			return true
		}
	}
}
