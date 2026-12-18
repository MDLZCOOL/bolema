package app

import (
	"golang.org/x/sys/unix"
	"os"
)

func terminalColors() bool {
	_, err := unix.IoctlGetTermios(int(os.Stdout.Fd()), unix.TCGETS)
	return err == nil
}
