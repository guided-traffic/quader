// Package config holds the two configurations of the fixture.
package config

// Config is the tree of cmd/quader.
type Config struct {
	Read      string    `yaml:"read"`
	Unread    string    `yaml:"unread"`
	Validated int       `yaml:"validated"`
	Defaulted int       `yaml:"defaulted"`
	Written   string    `yaml:"written"`
	Accessor  string    `yaml:"accessor"`
	NotCalled string    `yaml:"not_called"`
	Log       Log       `yaml:"log"`
	List      []Element `yaml:"list"`
}

// Log is a section both trees have.
type Log struct {
	Level    string `yaml:"level"`
	Override int    `yaml:"override"`
}

// Element is an element of a list.
type Element struct {
	Name string `yaml:"name"`
	Note string `yaml:"note"`
}

// BastionConfig is the tree of cmd/quader-bastion.
type BastionConfig struct {
	Log    Log           `yaml:"log"`
	Mapped BastionMapped `yaml:"mapped"`
	Same   BastionSame   `yaml:"same"`
}

// BastionMapped becomes a Mapped.
type BastionMapped struct {
	Used   string `yaml:"used"`
	Unused string `yaml:"unused"`
}

// BastionSame becomes a Mapped by conversion.
type BastionSame struct {
	Used   string `yaml:"used"`
	Unused string `yaml:"unused"`
}

// Mapped is the form the code reads.
type Mapped struct {
	Used   string
	Unused string
}

// Mapped returns the section in the form the code reads.
func (m BastionMapped) Mapped() Mapped { return Mapped{Used: m.Used, Unused: m.Unused} }

// Report collects the faults of a configuration.
type Report struct{ Faults []string }

// Validate reads what it checks.
func (c *Config) Validate(r *Report) {
	if c.Validated < 0 {
		r.Faults = append(r.Faults, "validated")
	}
}

// Finalize fills in what a file left out.
func (c *Config) Finalize() {
	if c.Defaulted == 0 {
		c.Defaulted = 1
	}
}

// Value reads a key for its caller.
func (c *Config) Value() string { return c.Accessor }

// Nobody has no caller.
func (c *Config) Nobody() string { return c.NotCalled }
