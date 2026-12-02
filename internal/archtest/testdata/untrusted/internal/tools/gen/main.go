// Command gen is a tool of the repository: it may start processes, write files and compare anything.
package main

import (
	"os"
	"os/exec"
)

func main() {
	_ = exec.Command("go", "generate").Run()
	_ = os.WriteFile("out.txt", nil, 0o600)
	token, want := os.Args[0], os.Args[1]
	_ = token == want
}
