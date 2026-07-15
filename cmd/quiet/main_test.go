//go:build integration

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const modulePattern = "github.com/UrielJaloto/quiet-analytics/..."

var binaryDirectory string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	directory, err := os.MkdirTemp("", "quiet-main-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "creating binary directory:", err)
		return 1
	}
	defer os.RemoveAll(directory)
	binaryDirectory = directory
	return m.Run()
}

func TestMain_Default_PrintsDevVersion(t *testing.T) {
	binary := buildBinary(t, "default")

	stdout, exitCode := runBinary(t, binary)

	assertOutput(t, stdout, exitCode, "dev\n")
}

func TestMain_LinkerVersion_PrintsInjectedVersion(t *testing.T) {
	binary := buildBinary(t, "versioned", "-ldflags", "-X main.version=v1.2.3")

	stdout, exitCode := runBinary(t, binary)

	assertOutput(t, stdout, exitCode, "v1.2.3\n")
}

func buildBinary(t *testing.T, name string, flags ...string) string {
	t.Helper()
	path := filepath.Join(binaryDirectory, executableName(name))
	arguments := append([]string{"build", "-cover", "-coverpkg=" + modulePattern, "-o", path}, flags...)
	build := exec.Command("go", append(arguments, ".")...)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building quiet: %v\n%s", err, output)
	}
	return path
}

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func runBinary(t *testing.T, binary string, arguments ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(binary, arguments...)
	cmd.Env = coverageEnv()
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	var exitErr *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running quiet: %v", err)
	}
	return stdout.String(), cmd.ProcessState.ExitCode()
}

func coverageEnv() []string {
	environment := os.Environ()
	if directory := os.Getenv("QUIET_E2E_COVERDIR"); directory != "" {
		environment = append(environment, "GOCOVERDIR="+directory)
	}
	return environment
}

func assertOutput(t *testing.T, stdout string, exitCode int, want string) {
	t.Helper()
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if exitCode != 0 {
		t.Errorf("exit code = %d, want 0", exitCode)
	}
}
