package evaluate

// imported reports whether the installation imports the ecosystem's advisory data (Options.Imports).
func (s *Service) imported(ecosystem string) bool { return s.o.Imports.Imported(ecosystem) }
