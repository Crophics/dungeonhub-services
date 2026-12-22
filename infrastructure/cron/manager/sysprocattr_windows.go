//go:build windows

package main

import "syscall"

// jobSysProcAttr: process groups (Setpgid) do not exist on Windows; this file only lets the manager build there.
func jobSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{}
}
