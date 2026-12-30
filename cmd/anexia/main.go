// Command anexia is a command-line interface for the Anexia Engine API.
package main

import (
	"fmt"
	"os"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func main() {
	if len(os.Args) == 4 && os.Args[1] == keychainHelper {
		if err := runKeychainHelper(os.Args[2], os.Args[3], os.Stdin, os.Stdout); err != nil {
			if keychainUnavailable(err) {
				os.Exit(keychainUnavailableExit)
			}
			os.Exit(1)
		}
		return
	}
	err := cli.Execute(cli.Deps{Stdout: os.Stdout, Stderr: os.Stderr, Keychain: systemKeychain{notices: os.Stderr}})
	if err == nil {
		return
	}

	fmt.Fprintf(os.Stderr, "anexia: %s\n", errmap.Message(err))
	os.Exit(errmap.ExitCode(err))
}
