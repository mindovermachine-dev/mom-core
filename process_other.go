//go:build !unix

package mom

import "os/exec"

func configureProcess(*exec.Cmd) {}
