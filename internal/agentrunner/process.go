package agentrunner

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// An agent that is a command and not a server runs as one process, which
// writes a line of JSON for each event to a file. It holds a lock while it
// lives, so there is never a second one, and everybody can see whether it runs.
const (
	lockFile   = "lock"
	inputFile  = "input"
	outputFile = "output.jsonl"
	inboxFile  = "inbox.jsonl"
)

// maxRead of the output at once.
const maxRead = 4 << 20

// Process is a request about the agent's process. Each operation uses a part.
type Process struct {
	Args   []string // spawn
	Input  string   // spawn: its standard input
	Offset int64    // read
	Line   string   // send
}

// Output is a part of what the process wrote.
type Output struct {
	Lines   string // complete lines
	Next    int64
	Running bool
}

func lock(dir, name string, how int) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// spawn starts the process, unless it was started before.
func spawn(dir string, p Process) error {
	if len(p.Args) == 0 {
		return errors.New("no command")
	}
	held, err := lock(dir, lockFile, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil // it runs
	}
	if err != nil {
		return err
	}
	defer func() { _ = held.Close() }()
	path := filepath.Join(dir, outputFile)
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		return nil // it has ended
	}
	if err := os.WriteFile(filepath.Join(dir, inputFile), []byte(p.Input), 0o600); err != nil {
		return err
	}
	input, err := os.Open(filepath.Join(dir, inputFile))
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = output.Close() }()
	cmd := exec.Command(p.Args[0], p.Args[1:]...) //nolint:noctx // it lives on after this program
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, output, nil
	cmd.ExtraFiles = []*os.File{held} // the lock lives as long as the process
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

func read(dir string, offset int64) (Output, error) {
	out := Output{Next: offset}
	// First, so that nothing is missing when it says that the process ended.
	held, err := lock(dir, lockFile, syscall.LOCK_SH|syscall.LOCK_NB)
	if out.Running = errors.Is(err, syscall.EWOULDBLOCK); !out.Running {
		if err != nil {
			return out, err
		}
		_ = held.Close()
	}
	f, err := os.Open(filepath.Join(dir, outputFile))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.NewSectionReader(f, offset, maxRead))
	if err != nil {
		return out, err
	}
	end := bytes.LastIndexByte(data, '\n') + 1
	if end == 0 && len(data) == maxRead {
		return out, fmt.Errorf("a line is longer than %d bytes", maxRead)
	}
	out.Lines, out.Next = string(data[:end]), offset+int64(end)
	return out, nil
}

// send writes a line that the process reads while it works.
func send(dir, line string) error {
	f, err := os.OpenFile(filepath.Join(dir, inboxFile), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(strings.ReplaceAll(line, "\n", " ") + "\n")
	return errors.Join(err, f.Close())
}
