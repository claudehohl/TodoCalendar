// zigcc is the C compiler for tools/build-linux.sh: Zig's, aimed at an old
// glibc and a sysroot. go's cgo starts a compiler by a plain name and
// splits its options at spaces, so this is a program of its own rather than
// a long command line.
//
// The Zig compiler is named in ZIG, the sysroot with the X11, Wayland and GL
// headers and libraries in SYSROOT.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// target names the oldest glibc the program should run on, that of Debian
// 11. Zig links against its own stubs for that version, so the program runs
// on every distribution with that glibc or a newer one.
const target = "x86_64-linux-gnu.2.31"

func main() {
	zig, sysroot := os.Getenv("ZIG"), os.Getenv("SYSROOT")
	if zig == "" || sysroot == "" {
		fmt.Fprintln(os.Stderr, "zigcc: ZIG and SYSROOT must be set")
		os.Exit(2)
	}
	args := append([]string{"cc", "-target", target,
		"-isystem", filepath.Join(sysroot, "usr/include"),
		"-L" + filepath.Join(sysroot, "usr/lib/x86_64-linux-gnu")}, os.Args[1:]...)
	cmd := exec.Command(zig, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			os.Exit(ee.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "zigcc:", err)
		os.Exit(2)
	}
}
