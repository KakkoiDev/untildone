package proc

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// door waits for a word on 3 and then becomes the program. When the writer is gone, nothing comes, and nothing begins.
const door = `read -r untildone_go <&3 && [ "$untildone_go" = go ] && exec 3<&- "$@"`

// NotKnown is the error of a program that did not begin because nobody could be told its number.
type NotKnown struct{ Err error }

func (e *NotKnown) Error() string { return e.Err.Error() }
func (e *NotKnown) Unwrap() error { return e.Err }

// StartHeld is Start for a program that must not outlive us unseen: it begins only after known(pid) has written its number down.
// Without this, a kill between the two leaves it running, and nobody knows of it.
func StartHeld(make func() *exec.Cmd, tries int, waiting func(seconds int, err error), known func(pid int) error) (*exec.Cmd, error) {
	return start(make, tries, waiting, func(cmd *exec.Cmd) error { return hold(cmd, (*exec.Cmd).Start, known) })
}

// StartSmall is StartHeld with the limit of SmallFiles.
func StartSmall(make func() *exec.Cmd, tries int, waiting func(seconds int, err error), known func(pid int) error) (*exec.Cmd, error) {
	return start(make, tries, waiting, func(cmd *exec.Cmd) error { return hold(cmd, SmallFiles, known) })
}

func hold(cmd *exec.Cmd, begin func(*exec.Cmd) error, known func(pid int) error) error {
	if err := runnable(cmd); err != nil {
		return err
	}
	read, write, err := os.Pipe() // no other program inherits these
	if err != nil {
		return err
	}
	defer read.Close()
	defer write.Close()
	cmd.Path, cmd.Args = "/bin/sh", append([]string{"sh", "-c", door, "sh"}, cmd.Args...)
	cmd.ExtraFiles = []*os.File{read} // 3
	if err := begin(cmd); err != nil {
		return err
	}
	if err := known(cmd.Process.Pid); err != nil {
		KillGroup(cmd.Process.Pid)
		cmd.Wait()
		return &NotKnown{err}
	}
	write.WriteString("go\n") // an error: it was killed meanwhile, and Wait tells
	return nil
}

// runnable gives the error that starting the program itself would give. Behind the door only the shell could tell.
func runnable(cmd *exec.Cmd) error {
	if cmd.Err != nil {
		return cmd.Err
	}
	path := cmd.Path
	if !filepath.IsAbs(path) && strings.Contains(path, "/") {
		path = filepath.Join(cmd.Dir, path)
	}
	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		err = syscall.EACCES
	} else if err == nil {
		err = unix.Access(path, unix.X_OK)
	}
	if err == nil {
		return nil
	}
	if bad, ok := err.(*fs.PathError); ok {
		err = bad.Err
	}
	return &fs.PathError{Op: "exec", Path: cmd.Path, Err: err}
}
