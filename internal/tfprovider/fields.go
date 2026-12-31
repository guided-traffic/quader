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
	kindSecret                       // a RepositorySecretField (R-REPO-033): a write-only value, a reference, and whether a value is stored
	// kindNamedValues is an array of objects of a name, a value and a flag that makes the value a RepositorySecretField (remote.headers,
	// R-REPO-036): the plain elements as a list of name and value, the secret ones as a write-only map by name, their references
	// as a map and the names of the stored values as a set (Q-TFP-44).
	kindNamedValues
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
	// required holds within an element of a list of objects only; every other member but a nullable one is optional and
	// computed, so the server's value stays when the configuration leaves it out (R-TFP-004).
	required bool
	// nullable is a member whose default is null: it is optional and not computed, so leaving it out plans null and clears the value
	// the server holds (Q-TFP-7790).
	nullable bool
	// zeroIsNull is set for an integer that may be null and whose value the server chooses when it is left out: 0 stands for the
	// API's null, and the text says what it means (Q-TFP-27900).
	zeroIsNull string

	// The plan-time validators of the member's schema (R-TFP-004). On a kindSecret, maxLength bounds the write-only value and
	// pattern the reference's file.
	enum                 []string
	not                  []string // values the schema excludes (not: const)
	pattern              string
	minLength, maxLength int // characters; 0 is no bound
	min, max             *int64
	minItems, maxItems   int // 0 is no bound
	unique               bool

	// item is, of kindStrings, the constraints of one item; of kindNamedValues, the kindSecret that bounds a secret value and its
	// reference.
	item    *field
	itemKey string  // kindStrings: an item a read gives as an object is that object's member itemKey (a Bastion's name)
	flag    string  // kindNamedValues: the boolean member of an element that makes its value a secret
	fields  []field // kindObject and kindObjects: the members; kindNamedValues: the name and the plain value
}

// bound is a pointer to an integer bound of the generated table.
func bound(v int64) *int64 { return &v }

// The attribute names a secret member adds to its object, and the write-only arguments it adds at the resource's top level
// (R-TFP-008, Q-TFP-21): remote.password becomes remote.password_secret_ref, remote.password_set, remote_password_wo and
// remote_password_wo_version; the list of named values remote.headers becomes remote.headers (the plain ones),
// remote.headers_secret_ref, remote.headers_set, remote_headers_wo and remote_headers_wo_version (Q-TFP-44).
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

// secretsOf lists the secret members of the table, a list of named values among them, in the table's order. A secret inside a list
// of objects has no top-level argument; the generator writes none.
func secretsOf(fs []field) []secretMember {
	var out []secretMember
	var walk func(fs []field, parents []string)
	walk = func(fs []field, parents []string) {
		for _, f := range fs {
			switch f.kind {
			case kindSecret, kindNamedValues:
				out = append(out, secretMember{parents: append([]string(nil), parents...), f: f})
			case kindObject:
				walk(f.fields, append(parents, f.name))
			}
		}
	}
	walk(fs, nil)
	return out
}
