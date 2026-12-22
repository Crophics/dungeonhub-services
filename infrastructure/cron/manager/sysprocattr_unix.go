//go:build !windows

package main

import "syscall"

// jobSysProcAttr keeps jobs in the manager's process group (Setpgid false) to avoid setpgid errors in Docker.
func jobSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: false}
}
