package main

import (
	"fmt"
	"io"

	"gitlab.rand0m.me/share/idp/backend/internal/docs"
)

// runDocs is `idp docs export <dir>`: it writes the embedded documentation site to <dir> and returns. It reads no
// configuration, credentials or database, so it is dispatched from main before the settings are loaded. The exit
// status is 2 for wrong arguments and 1 for a failure, such as a missing build or a folder that is not empty.
func runDocs(args []string, out io.Writer) int {
	const usage = "usage: idp docs export <dir>"
	if len(args) != 2 || args[0] != "export" {
		fmt.Fprintln(out, usage)
		return 2
	}
	site, _ := docs.Site()
	if err := docs.Export(args[1], site); err != nil {
		fmt.Fprintf(out, "idp: %v\n", err)
		return 1
	}
	return 0
}
