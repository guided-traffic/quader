package jobs

type KindSpec struct{ Queue string }

type Kind struct{ name string }

func DeclareKind(name string, spec KindSpec) Kind { return Kind{name: name} }
