package collection

import (
	"context"
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats/yamlscan"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The bounds of a meta/runtime.yml that is read for its requires_ansible (R-ANS-010, Q-ANS-177), those of the documentation's YAML
// (Q-ANS-174): the indicators (yamlscan.Indicators) are counted before the tree is built, the nodes while it is walked.
const (
	MaxRuntimeNodes      = 20_000
	MaxRuntimeIndicators = 2 * MaxRuntimeNodes
)

// maxRequiresAnsible bounds the stored value of requires_ansible; a specifier is a few dozen bytes.
const maxRequiresAnsible = 256

// runtimeFile keeps meta/runtime.yml beside its digest, as a [Tap] does, up to [MaxRuntimeBytes] of declared size. It never refuses an
// archive (Q-ANS-177).
type runtimeFile struct {
	found, tooLarge bool
	doc             []byte
}

func (f *runtimeFile) Wants(_ string, size int64) (int64, bool) {
	f.found, f.tooLarge = true, size > MaxRuntimeBytes
	return MaxRuntimeBytes, !f.tooLarge
}

func (f *runtimeFile) Take(_ string, body []byte) { f.doc = body }

// requiresAnsible is the field of the file, "" for a file without it and, with the reason unread, for one that is not read. The tree of the
// file is charged to the request before it is built; err is the memory guard's refusal or the end of the request, which say nothing of the
// file.
func (f *runtimeFile) requiresAnsible(ctx context.Context) (value string, unread, err error) {
	if f.tooLarge {
		return "", fmt.Errorf("%s is larger than %d bytes", RuntimeName, MaxRuntimeBytes), nil
	}
	ind := yamlscan.Indicators(f.doc)
	if ind > MaxRuntimeIndicators {
		return "", fmt.Errorf("meta/runtime.yml holds more than %d indicators of YAML", MaxRuntimeIndicators), nil
	}
	release, err := workmem.Charge(ctx, yamlscan.TreeCost(len(f.doc), ind))
	if err != nil {
		return "", nil, err
	}
	defer release()
	value, unread = requiresAnsible(f.doc)
	return value, unread, nil
}

// requiresAnsible reads the one scalar quader takes from meta/runtime.yml: the top-level key requires_ansible (R-ANS-010,
// Q-ANS-30). The document is decoded into a node tree, never into Go values, and the tree is walked and not interpreted: a document
// with an anchor, an alias, an explicit tag or a merge key, with more than [MaxRuntimeNodes] nodes,
// that is not a mapping at its top, or whose key is not a plain string is refused, so the parser's own expansion rules are never relied
// on. The caller turns the error into an empty field and a warning. The value is "" for a document without the key.
func requiresAnsible(doc []byte) (string, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return "", fmt.Errorf("meta/runtime.yml is not valid YAML")
	}
	if root.Kind == 0 {
		return "", nil // an empty document
	}
	nodes := 0
	var walk func(n *yaml.Node) error
	walk = func(n *yaml.Node) error {
		if nodes++; nodes > MaxRuntimeNodes {
			return fmt.Errorf("meta/runtime.yml has more than %d nodes", MaxRuntimeNodes)
		}
		if n.Kind == yaml.AliasNode || n.Anchor != "" || n.Style&yaml.TaggedStyle != 0 {
			return errors.New("meta/runtime.yml uses an anchor, an alias or a tag")
		}
		if n.Kind == yaml.ScalarNode && n.Tag == "!!merge" {
			return errors.New("meta/runtime.yml uses a merge key")
		}
		for _, c := range n.Content {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(&root); err != nil {
		return "", err
	}
	top := &root
	if top.Kind == yaml.DocumentNode {
		if len(top.Content) != 1 {
			return "", nil
		}
		top = top.Content[0]
	}
	if top.Kind != yaml.MappingNode {
		return "", errors.New("meta/runtime.yml is not a mapping")
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		k, v := top.Content[i], top.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Value != "requires_ansible" {
			continue
		}
		if v.Kind != yaml.ScalarNode || v.Tag != "!!str" || len(v.Value) > maxRequiresAnsible || !printable(v.Value) {
			return "", errors.New("requires_ansible is not a short plain string")
		}
		return v.Value, nil
	}
	return "", nil
}

// printable reports whether s holds no control character.
func printable(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
