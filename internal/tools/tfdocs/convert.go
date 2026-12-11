package main

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The JSON of `terraform providers schema -json`, as Terraform's command/jsonprovider writes it and terraform-json reads it: the
// members tfplugindocs renders. A member that is empty is left out, as Terraform leaves it out.
type jsonSchemas struct {
	FormatVersion string                  `json:"format_version"`
	Schemas       map[string]jsonProvider `json:"provider_schemas"`
}

type jsonProvider struct {
	Provider    *jsonSchema            `json:"provider,omitempty"`
	Resources   map[string]*jsonSchema `json:"resource_schemas,omitempty"`
	DataSources map[string]*jsonSchema `json:"data_source_schemas,omitempty"`
}

type jsonSchema struct {
	Version int64      `json:"version"`
	Block   *jsonBlock `json:"block,omitempty"`
}

type jsonBlock struct {
	Attributes      map[string]*jsonAttribute `json:"attributes,omitempty"`
	BlockTypes      map[string]*jsonBlockType `json:"block_types,omitempty"`
	Description     string                    `json:"description,omitempty"`
	DescriptionKind string                    `json:"description_kind,omitempty"`
	Deprecated      bool                      `json:"deprecated,omitempty"`
}

type jsonBlockType struct {
	NestingMode string     `json:"nesting_mode,omitempty"`
	Block       *jsonBlock `json:"block,omitempty"`
	MinItems    int64      `json:"min_items,omitempty"`
	MaxItems    int64      `json:"max_items,omitempty"`
}

type jsonAttribute struct {
	Type            json.RawMessage `json:"type,omitempty"`
	NestedType      *jsonNestedType `json:"nested_type,omitempty"`
	Description     string          `json:"description,omitempty"`
	DescriptionKind string          `json:"description_kind,omitempty"`
	Deprecated      bool            `json:"deprecated,omitempty"`
	Required        bool            `json:"required,omitempty"`
	Optional        bool            `json:"optional,omitempty"`
	Computed        bool            `json:"computed,omitempty"`
	Sensitive       bool            `json:"sensitive,omitempty"`
	WriteOnly       bool            `json:"write_only,omitempty"`
}

type jsonNestedType struct {
	Attributes  map[string]*jsonAttribute `json:"attributes,omitempty"`
	NestingMode string                    `json:"nesting_mode,omitempty"`
}

func convertProvider(resp *tfprotov6.GetProviderSchemaResponse) (jsonProvider, error) {
	var out jsonProvider
	var err error
	if out.Provider, err = convertSchema(resp.Provider); err != nil {
		return out, fmt.Errorf("the provider block: %w", err)
	}
	if out.Resources, err = convertSchemas(resp.ResourceSchemas); err != nil {
		return out, err
	}
	out.DataSources, err = convertSchemas(resp.DataSourceSchemas)
	return out, err
}

func convertSchemas(in map[string]*tfprotov6.Schema) (map[string]*jsonSchema, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make(map[string]*jsonSchema, len(in))
	for name, s := range in {
		c, err := convertSchema(s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out[name] = c
	}
	return out, nil
}

func convertSchema(s *tfprotov6.Schema) (*jsonSchema, error) {
	if s == nil {
		return nil, nil
	}
	b, err := convertBlock(s.Block)
	if err != nil {
		return nil, err
	}
	return &jsonSchema{Version: s.Version, Block: b}, nil
}

func convertBlock(b *tfprotov6.SchemaBlock) (*jsonBlock, error) {
	if b == nil {
		return nil, nil
	}
	out := &jsonBlock{Description: b.Description, DescriptionKind: kindOf(b.DescriptionKind), Deprecated: b.Deprecated}
	attrs, err := convertAttributes(b.Attributes)
	if err != nil {
		return nil, err
	}
	out.Attributes = attrs
	for _, nb := range b.BlockTypes {
		inner, err := convertBlock(nb.Block)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", nb.TypeName, err)
		}
		mode, ok := blockNesting(nb.Nesting)
		if !ok {
			return nil, fmt.Errorf("%s: nesting mode %d", nb.TypeName, nb.Nesting)
		}
		if out.BlockTypes == nil {
			out.BlockTypes = map[string]*jsonBlockType{}
		}
		out.BlockTypes[nb.TypeName] = &jsonBlockType{NestingMode: mode, Block: inner, MinItems: nb.MinItems, MaxItems: nb.MaxItems}
	}
	return out, nil
}

func convertAttributes(in []*tfprotov6.SchemaAttribute) (map[string]*jsonAttribute, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make(map[string]*jsonAttribute, len(in))
	for _, a := range in {
		c := &jsonAttribute{
			Description: a.Description, DescriptionKind: kindOf(a.DescriptionKind), Deprecated: a.Deprecated,
			Required: a.Required, Optional: a.Optional, Computed: a.Computed, Sensitive: a.Sensitive, WriteOnly: a.WriteOnly,
		}
		switch {
		case a.NestedType != nil:
			mode, ok := objectNesting(a.NestedType.Nesting)
			if !ok {
				return nil, fmt.Errorf("%s: nesting mode %d", a.Name, a.NestedType.Nesting)
			}
			inner, err := convertAttributes(a.NestedType.Attributes)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", a.Name, err)
			}
			c.NestedType = &jsonNestedType{Attributes: inner, NestingMode: mode}
		case a.Type != nil:
			sig, err := typeSignature(a.Type)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", a.Name, err)
			}
			t, err := json.Marshal(sig)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", a.Name, err)
			}
			c.Type = t
		default:
			return nil, fmt.Errorf("%s: an attribute without a type", a.Name)
		}
		out[a.Name] = c
	}
	return out, nil
}

// kindOf is the description kind as Terraform prints it; a description the provider gave without a kind is plain.
func kindOf(k tfprotov6.StringKind) string {
	if k == tfprotov6.StringKindMarkdown {
		return "markdown"
	}
	return "plain"
}

// blockNesting is a nested block's nesting mode as Terraform prints it.
func blockNesting(m tfprotov6.SchemaNestedBlockNestingMode) (string, bool) {
	switch m {
	case tfprotov6.SchemaNestedBlockNestingModeSingle:
		return "single", true
	case tfprotov6.SchemaNestedBlockNestingModeList:
		return "list", true
	case tfprotov6.SchemaNestedBlockNestingModeSet:
		return "set", true
	case tfprotov6.SchemaNestedBlockNestingModeMap:
		return "map", true
	case tfprotov6.SchemaNestedBlockNestingModeGroup:
		return "group", true
	}
	return "", false
}

// objectNesting is a nested attribute's nesting mode as Terraform prints it.
func objectNesting(m tfprotov6.SchemaObjectNestingMode) (string, bool) {
	switch m {
	case tfprotov6.SchemaObjectNestingModeSingle:
		return "single", true
	case tfprotov6.SchemaObjectNestingModeList:
		return "list", true
	case tfprotov6.SchemaObjectNestingModeSet:
		return "set", true
	case tfprotov6.SchemaObjectNestingModeMap:
		return "map", true
	}
	return "", false
}

// typeSignature is a type in the JSON form of cty's type signature, the form Terraform prints: a primitive as its name, a
// collection as ["list", element], an object as ["object", {name: type}] with the optional attributes' names third.
func typeSignature(t tftypes.Type) (any, error) {
	switch v := t.(type) {
	case tftypes.List:
		return collectionSignature("list", v.ElementType)
	case tftypes.Set:
		return collectionSignature("set", v.ElementType)
	case tftypes.Map:
		return collectionSignature("map", v.ElementType)
	case tftypes.Tuple:
		elems := make([]any, 0, len(v.ElementTypes))
		for _, e := range v.ElementTypes {
			sig, err := typeSignature(e)
			if err != nil {
				return nil, err
			}
			elems = append(elems, sig)
		}
		return []any{"tuple", elems}, nil
	case tftypes.Object:
		return objectSignature(v)
	}
	switch {
	case t.Is(tftypes.String):
		return "string", nil
	case t.Is(tftypes.Number):
		return "number", nil
	case t.Is(tftypes.Bool):
		return "bool", nil
	case t.Is(tftypes.DynamicPseudoType):
		return "dynamic", nil
	}
	return nil, fmt.Errorf("the type %s has no JSON form here", t)
}

func collectionSignature(kind string, elem tftypes.Type) (any, error) {
	sig, err := typeSignature(elem)
	if err != nil {
		return nil, err
	}
	return []any{kind, sig}, nil
}

func objectSignature(o tftypes.Object) (any, error) {
	attrs := make(map[string]any, len(o.AttributeTypes))
	for name, at := range o.AttributeTypes {
		sig, err := typeSignature(at)
		if err != nil {
			return nil, err
		}
		attrs[name] = sig
	}
	if len(o.OptionalAttributes) == 0 {
		return []any{"object", attrs}, nil
	}
	optional := make([]string, 0, len(o.OptionalAttributes))
	for name := range o.OptionalAttributes {
		optional = append(optional, name)
	}
	slices.Sort(optional)
	return []any{"object", attrs, optional}, nil
}
