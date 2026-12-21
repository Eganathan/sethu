//go:build !unix

package platform

import "os/exec"

func killGroup(*exec.Cmd) {}
