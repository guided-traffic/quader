package jobs

type KindSpec struct{ Queue string }

type Kind struct{ name string }

type EnqueueSpec struct {
	Kind     string
	DedupKey string
}

func DeclareKind(name string, spec KindSpec) Kind { return Kind{name: name} }

func EnqueueTx(k Kind, e EnqueueSpec) {}
