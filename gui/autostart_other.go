//go:build !darwin && !windows

package main

func autostartEnabled() (bool, error) { return false, errNoAutostart }
func setAutostart(bool) error         { return errNoAutostart }
