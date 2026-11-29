//go:build !windows

package browser

import (
	"log"
	"os/exec"
)

// openPlatform uses an explicitly approved executable
// without searching PATH for the initial launcher.
func openPlatform(platform string, target string) error {
	name, args, err := browserCommand(platform, target)
	if err != nil {
		return err
	}

	command := exec.Command(name, args...)
	command.Dir = "/"

	if err := command.Start(); err != nil {
		return errBrowserLaunch
	}

	go func() {
		if err := command.Wait(); err != nil {
			log.Print("browser launcher exited unsuccessfully")
		}
	}()

	return nil
}
