// The md command renders markdown source to the terminal with ANSI styling.
//
// Reads from stdin when no file arguments are given. Auto-detects terminal
// width via TIOCGWINSZ, falling back to the COLUMNS environment variable and
// then 80 columns. ANSI styling is suppressed when stdout is not a TTY or
// when NO_COLOR is set; --no-color forces it off explicitly.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

func main() {
	if err := run(os.Args[0], os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "md:", err)
		os.Exit(1)
	}
}

func run(prog string, args []string) error {
	fs := flag.NewFlagSet(prog, flag.ContinueOnError)
	var (
		width   int
		noColor bool
	)
	fs.IntVar(&width, "w", 0, "wrap width in columns (0 for auto)")
	fs.BoolVar(&noColor, "no-color", false, "disable ANSI styling")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), "Usage: md [flags] [FILE...]\n\nRenders markdown to the terminal. Reads stdin when no files are given.\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}

	src, err := readInput(fs.Args())
	if err != nil {
		return err
	}

	opts := renderOpts{
		width: chooseWidth(width, os.Stdout),
		color: !noColor && wantColor(os.Stdout),
	}
	return render(os.Stdout, src, opts)
}

func readInput(paths []string) ([]byte, error) {
	if len(paths) == 0 {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return b, nil
	}
	var out []byte
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if len(out) > 0 && len(b) > 0 && out[len(out)-1] != '\n' {
			out = append(out, '\n')
		}
		out = append(out, b...)
	}
	return out, nil
}

func chooseWidth(flagVal int, f *os.File) int {
	if flagVal > 0 {
		return flagVal
	}
	if w := terminalWidth(f); w > 0 {
		return w
	}
	if c := os.Getenv("COLUMNS"); c != "" {
		if n, err := strconv.Atoi(c); err == nil && n > 0 {
			return n
		}
	}
	return 80
}

func wantColor(f *os.File) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	return isTerminal(f)
}

type winsize struct {
	row, col, xpix, ypix uint16
}

func terminalWidth(f *os.File) int {
	if f == nil {
		return 0
	}
	var ws winsize
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		f.Fd(),
		syscall.TIOCGWINSZ,
		uintptr(unsafe.Pointer(&ws)),
	)
	if errno != 0 {
		return 0
	}
	return int(ws.col)
}

func isTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
