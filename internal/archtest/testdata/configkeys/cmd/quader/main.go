// Command quader is the product of the fixture.
package main

import (
	"example.test/fix/internal/app"
	"example.test/fix/internal/config"
)

func main() { println(app.Run(&config.Config{})) }
