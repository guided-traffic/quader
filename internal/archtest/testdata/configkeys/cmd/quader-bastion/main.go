// Command quader-bastion is the Bastion of the fixture.
package main

import (
	"example.test/fix/internal/bastion"
	"example.test/fix/internal/config"
)

func main() { println(bastion.Run(&config.BastionConfig{})) }
