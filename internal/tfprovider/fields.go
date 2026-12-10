package tfprovider

// The descriptor of a document's members (R-TFP-007, Q-TFP-5). blockgen (go generate) reads the members of Repository in
// api/openapi.yaml and writes them as a []field in repository_fields.gen.go; the code of fields_schema.go and fields_map.go turns
// the one table into the resource's and the data sources' schema, the plan-time validators, the request bodies, the state of an
// answer and the attribute a problem's pointer names. A format's block therefore costs no hand-written line: it is a member of
// Repository, regenerated.

// fieldKind is the shape of a member.
type fieldKind int

const (
	kindString  fieldKind = iota + 1 // a string, also an enum
	kindBool                         // a boolean
	kindInt                          // an integer
	kindStrings                      // an array of strings
	kindObject                       // an object with properties: a nested attribute
	kindObjects                      // an array of objects: a list of nested attributes
	kindSecret                       // a SecretField (R-REPO-033): a write-only value, a reference, and whether a value is stored
)

// blockKind marks a top-level member that applies to one class or one format only, refused at plan on another (R-TFP-004).
type blockKind int

const (
	blockShared blockKind = iota // every class and format
	blockClass                   // named by a class: local, remote, virtual
	blockFormat                  // named by a format: <format>, whose schema is <Format>Settings
)

// field is one member of a document.
type field struct {
	name        string // the attribute's name: the member's in snake case
	json        string // the member's name in the document
	kind        fieldKind
	block       blockKind
	description string
	// def is the schema's default of a scalar, as JSON. An element of a list of objects is sent whole and matched by position,
	// so its members are optional and not computed: one left out takes the default, and an answer of the default reads as left out.
	def string
	// required holds within an element of a list of objects only; every other member is optional and computed, so the server's
	// value stays when the configuration leaves it out (R-TFP-004).
	required bool

	// The plan-time validators of the member's schema (R-TFP-004). On a kindSecret, maxLength bounds the write-only value and
	// pattern the reference's file.
	enum                 []string
	not                  []string // values the schema excludes (not: const)
	pattern              string
	minLength, maxLength int // characters; 0 is no bound
	min, max             *int64
	minItems, maxItems   int // 0 is no bound
	unique               bool

	item    *field  // kindStrings: the constraints of one item
	itemKey string  // kindStrings: an item a read gives as an object is that object's member itemKey (a Bastion's name)
	fields  []field // kindObject and kindObjects: the members
}

// bound is a pointer to an integer bound of the generated table.
func bound(v int64) *int64 { return &v }

// The attribute names a secret member adds to its object, and the write-only arguments it adds at the resource's top level
// (R-TFP-008, Q-TFP-21): remote.password becomes remote.password_secret_ref, remote.password_set, remote_password_wo and
// remote_password_wo_version.
const (
	suffixSecretRef = "_secret_ref"
	suffixSet       = "_set"
	suffixWO        = "_wo"
	suffixWOVersion = "_wo_version"
)

// secretMember is a secret member of the table and where it is: the path of objects to it, by attribute name.
type secretMember struct {
	parents []string // attribute names from the top level to the object that holds it
	f       field
}

// woName is the top-level write-only argument of the secret: its path joined with _, then _wo.
func (s secretMember) woName() string { return s.prefix() + suffixWO }

// woVersionName is the version trigger beside it.
func (s secretMember) woVersionName() string { return s.prefix() + suffixWOVersion }

func (s secretMember) prefix() string {
	p := ""
	for _, n := range s.parents {
		p += n + "_"
	}
	return p + s.f.name
}

// pointer is the JSON pointer of the member in the document.
func (s secretMember) pointer(fs []field) string {
	p := ""
	for _, n := range s.parents {
		for _, f := range fs {
			if f.name == n {
				p += "/" + f.json
				fs = f.fields
				break
			}
		}
	}
	return p + "/" + s.f.json
}

// secretsOf lists the secret members of the table, in the table's order. A secret inside a list of objects has no top-level
// argument; the generator refuses one.
func secretsOf(fs []field) []secretMember {
	var out []secretMember
	var walk func(fs []field, parents []string)
	walk = func(fs []field, parents []string) {
		for _, f := range fs {
			switch f.kind {
			case kindSecret:
				out = append(out, secretMember{parents: append([]string(nil), parents...), f: f})
			case kindObject:
				walk(f.fields, append(parents, f.name))
			}
		}
	}
	walk(fs, nil)
	return out
}
