// Command mutation plants faults in a copy of the code, one at a time, and
// checks that the tests of the changed package catch each of them. It exits
// non-zero if a fault goes unnoticed or no longer fits the code. Run it from the
// module root, through make test-mutation. An argument such as internal/provider
// keeps to the faults of that package.
//
// MUTATION_CAUGHT names a file with the test that caught each fault in an earlier
// run. That test runs first. It only saves time: a fault counts as not caught
// after all tests of the package have passed with it, never before.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// mutant is one planted fault: old, found exactly once in file, becomes new.
type mutant struct {
	name, file, old, new string
}

func main() {
	start := time.Now()
	all, err := mutants()
	if err != nil {
		fail("list the mutants: %v", err)
	}
	listed := all
	if len(os.Args) > 1 {
		pkg := "./" + strings.Trim(strings.TrimPrefix(os.Args[1], "./"), "/")
		all = slices.DeleteFunc(slices.Clone(all), func(m mutant) bool { return packageOf(m) != pkg })
	}
	if len(all) == 0 {
		fail("there are no mutants")
	}
	caughtFile := os.Getenv("MUTATION_CAUGHT")
	known, err := readCaught(caughtFile)
	if err != nil {
		fail("%v", err)
	}

	workers := min(runtime.NumCPU(), 6, len(all))
	copies := make([]string, workers)
	for i := range copies {
		if copies[i], err = os.MkdirTemp("", "mutation"); err != nil {
			fail("%v", err)
		}
		defer os.RemoveAll(copies[i])
		if err := os.CopyFS(copies[i], os.DirFS(".")); err != nil {
			fail("copy the module: %v", err)
		}
	}
	// A test that already fails would seem to catch everything.
	pkgs := packages(all)
	each(copies, len(pkgs), func(dir string, i int) {
		if out, err := goTest(dir, pkgs[i], nil); err != nil {
			fail("the tests of %s fail without any mutant:\n%s", pkgs[i], out)
		}
	})
	// So would a known test that fails when it runs alone. It is reported and not
	// used.
	type alone struct{ pkg, test string }
	var tests []alone
	for _, m := range all {
		if test := known[m.name]; test != "" && !slices.Contains(tests, alone{packageOf(m), test}) {
			tests = append(tests, alone{packageOf(m), test})
		}
	}
	fails := make([]bool, len(tests))
	each(copies, len(tests), func(dir string, i int) {
		_, err := goTest(dir, tests[i].pkg, nil, "-run=^"+tests[i].test+"$")
		fails[i] = err != nil
	})
	count := 0
	unusable := map[alone]bool{}
	for i, test := range tests {
		if fails[i] {
			count++
			unusable[test] = true
			fmt.Printf("FAILS WITHOUT A FAULT: %s (%s)\n", test.test, test.pkg)
		}
	}
	fmt.Printf("tests tried without a fault: %d packages, %d known tests alone, %s\n",
		len(pkgs), len(tests), time.Since(start).Round(time.Second))

	problems, caught := make([]string, len(all)), make([]string, len(all))
	each(copies, len(all), func(dir string, i int) {
		first := known[all[i].name]
		if unusable[alone{packageOf(all[i]), first}] {
			first = ""
		}
		problems[i], caught[i] = try(dir, all[i], first)
	})

	first, missed := 0, 0
	for i, m := range all {
		if caught[i] != "" && caught[i] == known[m.name] {
			first++
		}
		if caught[i] != "" {
			known[m.name] = caught[i]
		}
	}
	if err := writeCaught(caughtFile, listed, known); err != nil {
		fail("%v", err)
	}
	for i, problem := range problems {
		if problem != "" {
			count++
			missed++
			fmt.Printf("%s: %s (%s)\n", problem, all[i].name, all[i].file)
		}
	}
	fmt.Printf("%d mutants, %d caught (%d by the known test), %d problems, %s\n",
		len(all), len(all)-missed, first, count, time.Since(start).Round(time.Second))
	if count > 0 {
		// os.Exit skips the deferred removal; the container is removed anyway.
		os.Exit(1)
	}
}

// each calls do for 0 to n-1, one call at a time in each copy.
func each(copies []string, n int, do func(dir string, i int)) {
	next := make(chan int)
	var wg sync.WaitGroup
	for _, dir := range copies {
		wg.Go(func() {
			for i := range next {
				do(dir, i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

// try plants m in the copy at dir, runs the tests and restores the file. It
// returns no problem if the tests caught the fault, and the test that did, if the
// output names one. A catch is a test that fails twice on the fault. The test known
// runs first, if there is one; unless it catches the fault, all tests of the
// package run.
func try(dir string, m mutant, known string) (problem, test string) {
	file := filepath.Join(dir, m.file)
	original, err := os.ReadFile(file)
	if err != nil {
		return "CANNOT READ", ""
	}
	if n := strings.Count(string(original), m.old); n != 1 {
		return fmt.Sprintf("STALE, old text found %d times", n), ""
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(original), m.old, m.new, 1)), 0o644); err != nil {
		return "CANNOT WRITE", ""
	}
	defer func() {
		if err := os.WriteFile(file, original, 0o644); err != nil {
			fail("restore %s: %v", file, err)
		}
	}()

	pkg := packageOf(m)
	if _, err := run(dir, "test", "-c", "-vet=off", "-trimpath", "-o", os.DevNull, pkg); err != nil {
		return "DOES NOT COMPILE", ""
	}
	if known != "" {
		out, err := goTest(dir, pkg, nil, "-run=^"+known+"$")
		if err != nil && verdict(out) == "" && failedTest(out) == known && failsAgain(dir, pkg, known) {
			return "", known
		}
	}
	// Tests that failed once and then passed on the same fault.
	var unsure []string
	for {
		out, err := goTest(dir, pkg, unsure)
		if err == nil && len(unsure) > 0 {
			return "CAUGHT ONLY SOMETIMES, by " + strings.Join(unsure, ", "), ""
		}
		if err == nil {
			return "NOT CAUGHT", ""
		}
		if problem := verdict(out); problem != "" {
			return problem, ""
		}
		test := failedTest(out)
		if failsAgain(dir, pkg, test) {
			return "", test
		}
		if test == "" || slices.Contains(unsure, test) {
			return "CAUGHT ONLY SOMETIMES, by a test without a name", ""
		}
		unsure = append(unsure, test)
	}
}

// failsAgain runs test a second time on the same fault, so that a test that fails
// by chance does not count as a catch. Without a name all tests run again.
func failsAgain(dir, pkg, test string) bool {
	var only []string
	if test != "" {
		only = []string{"-run=^" + test + "$"}
	}
	out, err := goTest(dir, pkg, nil, only...)
	return err != nil && verdict(out) == ""
}

// verdict returns "" if out, of tests that did not pass, shows that one of them
// failed, and else why they say nothing about the fault.
func verdict(out string) string {
	switch {
	case strings.Contains(out, "panic: test timed out"):
		return "TIMED OUT"
	case strings.Contains(out, "connect to test server"), strings.Contains(out, "too many clients"):
		return "NO DATABASE"
	case strings.Contains(out, "--- FAIL"), strings.Contains(out, "panic:"):
		return ""
	}
	return "TESTS DID NOT RUN"
}

var failLine = regexp.MustCompile(`(?m)^--- FAIL: (Test[^/\s]+)`)

// failedTest returns the first test that out reports as failed, or "".
func failedTest(out string) string {
	if found := failLine.FindStringSubmatch(out); found != nil {
		return found[1]
	}
	return ""
}

// goTest leaves the comparison test out: the list measures whether the scenario
// tests are enough on their own. It also leaves out the TestLogin tests: they
// set the password of a role that belongs to the whole server, against which
// the copies run their tests at the same time. skip names more tests to leave out.
func goTest(dir, pkg string, skip []string, more ...string) (string, error) {
	args := []string{"test", "-vet=off", "-trimpath", "-failfast", "-count=1", "-timeout=5m",
		"-skip=" + strings.Join(append([]string{"^(TestCompare|TestLogin)"}, anchored(skip)...), "|")}
	return run(dir, append(append(args, more...), pkg)...)
}

func anchored(tests []string) []string {
	var patterns []string
	for _, test := range tests {
		patterns = append(patterns, "^"+test+"$")
	}
	return patterns
}

func run(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func packageOf(m mutant) string {
	// The migrations are tested by the package above them.
	return "./" + strings.TrimSuffix(path.Dir(m.file), "/migrations")
}

func packages(all []mutant) []string {
	var list []string
	for _, m := range all {
		list = append(list, packageOf(m))
	}
	slices.Sort(list)
	return slices.Compact(list)
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
