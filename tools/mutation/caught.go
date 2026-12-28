package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// readCaught returns the test that caught each fault in an earlier run, by the
// name of the fault. file has a line for each: name, tab, test. No file named
// means that nothing is known.
func readCaught(file string) (map[string]string, error) {
	known := map[string]string{}
	if file == "" {
		return known, nil
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read the known tests: %w", err)
	}
	for line := range strings.Lines(string(text)) {
		if name, test, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			known[name] = test
		}
	}
	return known, nil
}

// writeCaught writes the known tests of the faults in listed; those of faults
// that are gone are dropped.
func writeCaught(file string, listed []mutant, known map[string]string) error {
	if file == "" {
		return nil
	}
	var lines []string
	for _, m := range listed {
		if test := known[m.name]; test != "" {
			lines = append(lines, m.name+"\t"+test+"\n")
		}
	}
	slices.Sort(lines)
	// The file is mounted into the container, so it is written in place.
	if err := os.WriteFile(file, []byte(strings.Join(slices.Compact(lines), "")), 0o644); err != nil {
		return fmt.Errorf("write the known tests: %w", err)
	}
	return nil
}
