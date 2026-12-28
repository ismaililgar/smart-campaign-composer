// Command mutation plants faults in a copy of the code, one at a time, and
// checks that the tests of the changed package catch each of them. It exits
// non-zero if a fault goes unnoticed or no longer fits the code. Run it from the
// module root, through make test-mutation.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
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
	if len(all) == 0 {
		fail("there are no mutants")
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
	for _, pkg := range packages(all) {
		if out, err := goTest(copies[0], pkg); err != nil {
			fail("the tests of %s fail without any mutant:\n%s", pkg, out)
		}
	}

	problems := make([]string, len(all))
	next := make(chan int)
	var wg sync.WaitGroup
	for _, dir := range copies {
		wg.Go(func() {
			for i := range next {
				problems[i] = try(dir, all[i])
			}
		})
	}
	for i := range all {
		next <- i
	}
	close(next)
	wg.Wait()

	count := 0
	for i, problem := range problems {
		if problem != "" {
			count++
			fmt.Printf("%s: %s (%s)\n", problem, all[i].name, all[i].file)
		}
	}
	fmt.Printf("%d mutants, %d caught, %d problems, %s\n",
		len(all), len(all)-count, count, time.Since(start).Round(time.Second))
	if count > 0 {
		// os.Exit skips the deferred removal; the container is removed anyway.
		os.Exit(1)
	}
}

// try plants m in the copy at dir, runs the tests and restores the file. It
// returns "" if the tests caught the fault.
func try(dir string, m mutant) string {
	file := filepath.Join(dir, m.file)
	original, err := os.ReadFile(file)
	if err != nil {
		return "CANNOT READ"
	}
	if n := strings.Count(string(original), m.old); n != 1 {
		return fmt.Sprintf("STALE, old text found %d times", n)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(original), m.old, m.new, 1)), 0o644); err != nil {
		return "CANNOT WRITE"
	}
	defer func() {
		if err := os.WriteFile(file, original, 0o644); err != nil {
			fail("restore %s: %v", file, err)
		}
	}()

	pkg := packageOf(m)
	if _, err := run(dir, "test", "-c", "-vet=off", "-trimpath", "-o", os.DevNull, pkg); err != nil {
		return "DOES NOT COMPILE"
	}
	out, err := goTest(dir, pkg)
	switch {
	case err == nil:
		return "NOT CAUGHT"
	case strings.Contains(out, "panic: test timed out"):
		return "TIMED OUT"
	case strings.Contains(out, "connect to test server"), strings.Contains(out, "too many clients"):
		return "NO DATABASE"
	case strings.Contains(out, "--- FAIL"), strings.Contains(out, "panic:"):
		return ""
	}
	return "TESTS DID NOT RUN"
}

// goTest leaves the comparison test out: the list measures whether the scenario
// tests are enough on their own. It also leaves out the TestLogin tests: they
// set the password of a role that belongs to the whole server, against which
// the copies run their tests at the same time.
func goTest(dir, pkg string) (string, error) {
	return run(dir, "test", "-vet=off", "-trimpath", "-failfast", "-count=1", "-timeout=5m", "-skip=^(TestCompare|TestLogin)", pkg)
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
