// Command japp helps students check out Java lecture exercises.
package main

import (
	"os"

	"github.com/jappuccini/japp/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
