// Package crashos stands in for package os in the rexdiff that the crash
// tests build. It has only the functions that the files in crashFiles use, so
// a new one does not compile until it is added here.
//
// Each call that touches a file is one step. CRASH_DIR names a directory
// with these files:
//
//   - steps gets a line for each step.
//   - fault has a step and a fault, such as "3 kill". The fault happens just
//     before that step.
//   - gate has the number of steps that can run. The next one waits until the
//     file is gone.
package crashos

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// The faults.
const (
	HangUp   = "hangup"   // SIGHUP, as when the pane closes
	Panic    = "panic"    // a bug in rexdiff
	Kill     = "kill"     // SIGKILL
	Torn     = "torn"     // half of a write, then SIGKILL
	Full     = "full"     // the disk is full from this step on
	ReadOnly = "readonly" // the disk is read-only from this step on
)

type kind int

const (
	read   kind = iota // works on each disk
	change             // works on a full disk
	grow               // needs space
)

// step runs do as the next step, unless the fault stops it. torn, if not
// nil, does half of it.
func step(k kind, op, path string, do, torn func() error) error {
	dir := os.Getenv("CRASH_DIR")
	if dir == "" {
		return do()
	}
	n := count(filepath.Join(dir, "steps"), op+" "+filepath.Base(path))
	for allowed, gated := number(filepath.Join(dir, "gate")); gated && n > allowed; {
		time.Sleep(time.Millisecond)
		allowed, gated = number(filepath.Join(dir, "gate"))
	}

	var at int
	var fault string
	b, _ := os.ReadFile(filepath.Join(dir, "fault"))
	_, _ = fmt.Sscan(string(b), &at, &fault)
	switch {
	case at == 0 || n < at:
	case fault == Full && k == grow:
		return &os.PathError{Op: op, Path: path, Err: syscall.ENOSPC}
	case fault == ReadOnly && k != read:
		return &os.PathError{Op: op, Path: path, Err: syscall.EROFS}
	case n > at:
	case fault == Torn && torn != nil:
		_ = torn()
		die()
	case fault == Kill:
		die()
	case fault == Panic:
		panic("crash test")
	case fault == HangUp:
		_ = syscall.Kill(os.Getpid(), syscall.SIGHUP)
		time.Sleep(50 * time.Millisecond) // let rexdiff see the signal first
	}
	return do()
}

// count adds a line to the log and returns the number of lines. The log has
// the count, and not a variable, because an update replaces the process.
func count(log, line string) int {
	f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		panic(err)
	}
	_, _ = f.WriteString(line + "\n")
	_ = f.Close()
	b, _ := os.ReadFile(log)
	return bytes.Count(b, []byte("\n"))
}

func number(path string) (n int, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	n, _ = strconv.Atoi(string(b))
	return n, true
}

func die() {
	_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	select {}
}

// The rest of package os that crashFiles use. It changes no file.
//
//nolint:revive // the names are those of package os
const (
	O_RDONLY          = os.O_RDONLY
	O_RDWR            = os.O_RDWR
	PathListSeparator = os.PathListSeparator
)

//nolint:revive // the documentation is in package os
var (
	DirFS    = os.DirFS
	SameFile = os.SameFile
	Stat     = os.Stat
)

// File is an os.File whose writes are steps.
type File struct{ *os.File }

// Write is a step.
func (f *File) Write(b []byte) (n int, err error) {
	err = step(grow, "write", f.Name(), func() error {
		n, err = f.File.Write(b)
		return err
	}, func() error {
		_, err := f.File.Write(b[:len(b)/2])
		return err
	})
	return n, err
}

// CreateTemp is a step.
func CreateTemp(dir, pattern string) (f *File, err error) {
	err = step(grow, "create", pattern, func() error {
		g, err := os.CreateTemp(dir, pattern)
		f = &File{g}
		return err
	}, nil)
	return f, err
}

// OpenFile is a step. No caller creates a file with it.
func OpenFile(path string, flag int, perm os.FileMode) (f *File, err error) {
	k := read
	if flag != O_RDONLY {
		k = change
	}
	err = step(k, "open", path, func() error {
		g, err := os.OpenFile(path, flag, perm)
		f = &File{g}
		return err
	}, nil)
	return f, err
}

// ReadFile is a step.
func ReadFile(path string) (b []byte, err error) {
	err = step(read, "read", path, func() error { b, err = os.ReadFile(path); return err }, nil)
	return b, err
}

// Mkdir is a step.
func Mkdir(path string, perm os.FileMode) error {
	return step(grow, "mkdir", path, func() error { return os.Mkdir(path, perm) }, nil)
}

// MkdirAll is a step.
func MkdirAll(path string, perm os.FileMode) error {
	return step(grow, "mkdir", path, func() error { return os.MkdirAll(path, perm) }, nil)
}

// Remove is a step.
func Remove(path string) error {
	return step(change, "remove", path, func() error { return os.Remove(path) }, nil)
}

// Rename is a step.
func Rename(from, to string) error {
	return step(change, "rename", to, func() error { return os.Rename(from, to) }, nil)
}
