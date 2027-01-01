package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// Startup/configuration failures exit 1 and must never cause a restart loop.
func supervise(exe string, args []string) error {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	delay := time.Second
	for {
		cmd := exec.Command(exe, args...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = append(os.Environ(), "POKERBAY_WORKER=1")
		start := time.Now()
		if err := cmd.Start(); err != nil {
			return err
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case sig := <-signals:
			if cmd.Process.Signal(sig) != nil {
				cmd.Process.Kill()
			}
			<-done
			return nil
		case err := <-done:
			if err == nil {
				return nil
			}
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() == 1 {
				return err
			}
			fmt.Fprintln(os.Stderr, "房间进程异常退出，正在重启", err)
		}
		if time.Since(start) > time.Minute {
			delay = time.Second
		}
		select {
		case <-signals:
			return nil
		case <-time.After(delay):
		}
		delay = min(delay*2, 15*time.Second)
	}
}
