// Command gopwt adds power assertions to go test -toolexec=gopwt.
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

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: go test -toolexec=gopwt [packages]")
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

func run(tool string, args []string) error {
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
