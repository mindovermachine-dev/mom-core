//go:build !unix

package insitu

import "os/exec"

func configureProcess(*exec.Cmd) {}
