// Command gopwt adds power assertions to Go tests.
//
// Run go tool gopwt test [go test arguments] with the module's tool
// dependency, or use an installed wrapper with go test -toolexec=gopwt.
package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const usage = "usage: go tool gopwt test [go test arguments]\n       go test -toolexec=gopwt [go test arguments]"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-h", "--help", "help":
			fmt.Println(usage)
			return
		}
	}
	// Go supplies the path of the underlying tool in -toolexec mode.
	if len(os.Args) < 2 || (os.Args[1] != "test" && !filepath.IsAbs(os.Args[1])) {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			os.Exit(e.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "gopwt:", err)
		os.Exit(1)
	}
}

// testArgs selects this executable as the wrapper, even when go tool ran
// it from the build cache and a different gopwt is installed on PATH.
func testArgs(exe string, args []string) ([]string, error) {
	// Go splits -toolexec into words. Its quotes do not interpret escapes,
	// so preserve backslashes in Windows paths.
	if strings.ContainsAny(exe, " \t\n\r") {
		switch {
		case !strings.Contains(exe, `"`):
			exe = `"` + exe + `"`
		case !strings.Contains(exe, "'"):
			exe = "'" + exe + "'"
		default:
			return nil, fmt.Errorf("cannot quote executable path %q for -toolexec", exe)
		}
	}

	// -C must come first. Leave all other arguments, including -args,
	// to go test so its flags and the test binary's flags stay separate.
	prefix := 0
	if len(args) > 0 {
		switch {
		case args[0] == "-C" || args[0] == "--C":
			if len(args) == 1 {
				return []string{"test", args[0]}, nil // let Go diagnose a missing directory
			}
			prefix = 2
		case strings.HasPrefix(args[0], "-C=") || strings.HasPrefix(args[0], "--C="):
			prefix = 1
		}
	}
	argv := append([]string{"test"}, args[:prefix]...)
	argv = append(argv, "-toolexec="+exe)
	return append(argv, args[prefix:]...), nil
}

func run(tool string, args []string) error {
	if tool == "test" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		args, err = testArgs(exe, args)
		if err != nil {
			return err
		}
		tool = "go"
	}
	cmd := exec.Command(tool, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if strings.TrimSuffix(filepath.Base(tool), ".exe") != "compile" {
		return cmd.Run()
	}
	if len(args) == 1 && args[0] == "-V=full" {
		cmd.Stdout = nil
		out, err := cmd.Output()
		if err != nil {
			return err
		}
		return version(out)
	}

	// The go command has already selected the files, flags and dependencies.
	// Keep the compiler's original argument order and only swap changed files.
	changes, err := instrument(args)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		return cmd.Run()
	}
	dir, err := os.MkdirTemp("", "gopwt-*")
	if err != nil {
		return err
	}
	if os.Getenv("GOPWT_DEBUG") == "" {
		defer os.RemoveAll(dir)
	} else {
		fmt.Fprintln(os.Stderr, "gopwt: keeping instrumented files in", dir)
	}
	for i, content := range changes {
		path := filepath.Join(dir, filepath.Base(args[i]))
		if err := os.WriteFile(path, content, 0600); err != nil {
			return err
		}
		cmd.Args[i+1] = path
	}
	return cmd.Run()
}

// cmd/go keys the cache by the compiler's -V=full output. For devel toolchains
// it uses only the last component of the final buildID= field, so append our
// digest without a space or slash. Rebuilding gopwt also invalidates the key.
func version(out []byte) error {
	name, err := os.Executable()
	if err != nil {
		return err
	}
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return err
	}
	_, err = fmt.Printf("%s+gopwt=%x\n", strings.TrimSpace(string(out)), sum.Sum(nil))
	return err
}
