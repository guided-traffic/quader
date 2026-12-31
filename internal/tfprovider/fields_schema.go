package tfprovider

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The types and schemas of the table's members (fields.go).
//
// In a resource a member is optional and computed (R-TFP-004): what the configuration leaves out keeps the server's value, and a
// refresh takes it. A nullable member is optional alone: left out it plans null, which clears it (Q-TFP-7790). A top-level member keeps
// its prior value, null included, so a block of another class or format stays null; a nested member keeps a prior value that is not
// null, so a member the server fills when its block is first set is read from the answer instead of planned as null.

// attrType is the Terraform type of a member.
func (f field) attrType() attr.Type {
	switch f.kind {
	case kindString:
		return types.StringType
	case kindBool:
		return types.BoolType
	case kindInt:
		return types.Int64Type
	case kindStrings:
		return types.ListType{ElemType: types.StringType}
	case kindObject:
		return objectType(f.fields)
	case kindObjects:
		return types.ListType{ElemType: objectType(f.fields)}
	}
	panic("tfprovider: a secret member has no type of its own")
}

// objectType is the type of an object of the members; a secret adds its reference and whether a value is stored, a list of named
// values its plain elements, its references by name and the names of its stored values.
func objectType(fs []field) types.ObjectType {
	m := make(map[string]attr.Type, len(fs))
	for _, f := range fs {
		switch f.kind {
		case kindSecret:
			m[f.name+suffixSecretRef] = types.StringType
			m[f.name+suffixSet] = types.BoolType
		case kindNamedValues:
			m[f.name] = types.ListType{ElemType: objectType(f.fields)}
			m[f.name+suffixSecretRef] = types.MapType{ElemType: types.StringType}
			m[f.name+suffixSet] = types.SetType{ElemType: types.StringType}
		default:
			m[f.name] = f.attrType()
		}
	}
	return types.ObjectType{AttrTypes: m}
}

// level is where a member sits: a member of an element of a list of objects is neither computed nor kept from the state, because
// the state's element at the same position may be another (a host inserted before one that receives the credentials).
type level int

const (
	levelTop level = iota
	levelNested
	levelElement
)

// resourceAttributes are the resource's attributes of the members at the level.
func resourceAttributes(fs []field, at level) map[string]schema.Attribute {
	m := make(map[string]schema.Attribute, len(fs))
	for _, f := range fs {
		if f.kind == kindSecret {
			m[f.name+suffixSecretRef] = schema.StringAttribute{
				Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
				Description: "A file under the server's config_as_code.secrets_dir, <domain>/<name>, read in place of a stored value " +
					"(a reference is no secret). " + f.description,
				Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(f.pattern), "a reference <domain>/<name>")},
			}
			// Whether a sealed value is stored, as the read says it: a value removed in the screen plans its write-only value
			// again (R-TFP-008). The plan of the resource sets it; nothing else does.
			m[f.name+suffixSet] = schema.BoolAttribute{
				Computed: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
				Description: "Whether the server holds a sealed value; the value is never read.",
			}
			continue
		}
		if f.kind == kindNamedValues {
			f.namedAttributes(m)
			continue
		}
		m[f.name] = f.resourceAttribute(at)
	}
	return m
}

// plainFields are the members of a list of named values' plain element: the name and the value as a string.
func (f field) plainFields() []field {
	plain := append([]field(nil), f.fields...)
	plain[1].description = "The value, stored and read as it is."
	return plain
}

// namedAttributes are the attributes of a list of named values in its object (Q-TFP-44): the plain elements, the references by
// name and the names of the stored values. The values themselves are the write-only map at the top level.
func (f field) namedAttributes(m map[string]schema.Attribute) {
	m[f.name] = field{
		kind: kindObjects, fields: f.plainFields(), maxItems: f.maxItems,
		description: "The elements that are not sensitive, in the order a write sends them; a sensitive value is given by name in the " +
			"write-only map at the top level. " + f.description,
	}.resourceAttribute(levelNested)
	m[f.name+suffixSecretRef] = schema.MapAttribute{
		Optional: true, Computed: true, ElementType: types.StringType,
		PlanModifiers: []planmodifier.Map{mapplanmodifier.UseNonNullStateForUnknown()},
		Description: "The sensitive values given as a file under the server's config_as_code.secrets_dir, <domain>/<name>, by name " +
			"(a reference is no secret).",
		Validators: []validator.Map{
			mapvalidator.KeysAre(f.fields[0].stringValidators()...),
			mapvalidator.ValueStringsAre(stringvalidator.RegexMatches(regexp.MustCompile(f.item.pattern), "a reference <domain>/<name>")),
		},
	}
	// The names whose sealed value is stored, as the read says it: a value removed in the screen plans its write-only value again
	// (R-TFP-008). The plan of the resource sets it; nothing else does.
	m[f.name+suffixSet] = schema.SetAttribute{
		Computed: true, ElementType: types.StringType, PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
		Description: "The names whose sealed value the server holds; a value is never read.",
	}
}

func (f field) resourceAttribute(at level) schema.Attribute {
	if at == levelElement || f.nullable {
		return f.elementAttribute()
	}
	top := at == levelTop
	switch f.kind {
	case kindString:
		pm := stringplanmodifier.UseNonNullStateForUnknown()
		if top {
			pm = stringplanmodifier.UseStateForUnknown()
		}
		return schema.StringAttribute{
			Optional: true, Computed: true, Description: f.description,
			Validators: f.stringValidators(), PlanModifiers: []planmodifier.String{pm},
		}
	case kindBool:
		pm := boolplanmodifier.UseNonNullStateForUnknown()
		if top {
			pm = boolplanmodifier.UseStateForUnknown()
		}
		return schema.BoolAttribute{Optional: true, Computed: true, Description: f.description, PlanModifiers: []planmodifier.Bool{pm}}
	case kindInt:
		pm := int64planmodifier.UseNonNullStateForUnknown()
		if top {
			pm = int64planmodifier.UseStateForUnknown()
		}
		desc := f.description
		if f.zeroIsNull != "" {
			desc += " " + f.zeroIsNull
		}
		return schema.Int64Attribute{
			Optional: true, Computed: true, Description: desc,
			Validators: f.intValidators(), PlanModifiers: []planmodifier.Int64{pm},
		}
	case kindStrings:
		pm := listplanmodifier.UseNonNullStateForUnknown()
		if top {
			pm = listplanmodifier.UseStateForUnknown()
		}
		return schema.ListAttribute{
			Optional: true, Computed: true, Description: f.description,
			ElementType: types.StringType, Validators: f.listValidators(), PlanModifiers: []planmodifier.List{pm},
		}
	case kindObject:
		pm := objectplanmodifier.UseNonNullStateForUnknown()
		if top {
			pm = objectplanmodifier.UseStateForUnknown()
		}
		return schema.SingleNestedAttribute{
			Optional: true, Computed: true, Description: f.description,
			Attributes: resourceAttributes(f.fields, levelNested), PlanModifiers: []planmodifier.Object{pm},
		}
	case kindObjects:
		pm := listplanmodifier.UseNonNullStateForUnknown()
		if top {
			pm = listplanmodifier.UseStateForUnknown()
		}
		return schema.ListNestedAttribute{
			Optional: true, Computed: true, Description: f.description,
			NestedObject: schema.NestedAttributeObject{Attributes: resourceAttributes(f.fields, levelElement)},
			Validators:   f.listValidators(), PlanModifiers: []planmodifier.List{pm},
		}
	}
	panic("tfprovider: no attribute for the kind of " + f.json)
}

// elementAttribute is an attribute that is never computed: a member of an element of a list of objects, required or optional as its
// schema says, and a nullable member.
func (f field) elementAttribute() schema.Attribute {
	desc := f.description
	if f.nullable {
		desc += " Left out it is null: a value set elsewhere is cleared."
	}
	if f.def != "" {
		desc += " Left out: " + f.def + "."
	}
	switch f.kind {
	case kindString:
		return schema.StringAttribute{Required: f.required, Optional: !f.required, Description: desc, Validators: f.stringValidators()}
	case kindBool:
		return schema.BoolAttribute{Required: f.required, Optional: !f.required, Description: desc}
	case kindInt:
		return schema.Int64Attribute{Required: f.required, Optional: !f.required, Description: desc, Validators: f.intValidators()}
	case kindStrings:
		return schema.ListAttribute{
			Required: f.required, Optional: !f.required, Description: desc, ElementType: types.StringType,
			Validators: f.listValidators(),
		}
	}
	panic("tfprovider: an element of a list of objects or a nullable member has no attribute for the kind of " + f.json)
}

// dataAttributes are a data source's attributes of the members: every one computed.
func dataAttributes(fs []field) map[string]dschema.Attribute {
	m := make(map[string]dschema.Attribute, len(fs))
	for _, f := range fs {
		switch f.kind {
		case kindSecret:
			m[f.name+suffixSecretRef] = dschema.StringAttribute{Computed: true, Description: "The reference of " + f.json + ", if it is one."}
			m[f.name+suffixSet] = dschema.BoolAttribute{Computed: true, Description: "Whether the server holds a sealed value of " + f.json + "."}
		case kindNamedValues:
			m[f.name] = dschema.ListNestedAttribute{
				Computed: true, Description: "The elements of " + f.json + " whose value is no secret. " + f.description,
				NestedObject: dschema.NestedAttributeObject{Attributes: dataAttributes(f.plainFields())},
			}
			m[f.name+suffixSecretRef] = dschema.MapAttribute{
				Computed: true, ElementType: types.StringType,
				Description: "The references of the sensitive elements of " + f.json + ", by name.",
			}
			m[f.name+suffixSet] = dschema.SetAttribute{
				Computed: true, ElementType: types.StringType,
				Description: "The names of the elements of " + f.json + " whose sealed value the server holds.",
			}
		case kindString:
			m[f.name] = dschema.StringAttribute{Computed: true, Description: f.description}
		case kindBool:
			m[f.name] = dschema.BoolAttribute{Computed: true, Description: f.description}
		case kindInt:
			m[f.name] = dschema.Int64Attribute{Computed: true, Description: f.description}
		case kindStrings:
			m[f.name] = dschema.ListAttribute{Computed: true, ElementType: types.StringType, Description: f.description}
		case kindObject:
			m[f.name] = dschema.SingleNestedAttribute{Computed: true, Description: f.description, Attributes: dataAttributes(f.fields)}
		case kindObjects:
			m[f.name] = dschema.ListNestedAttribute{
				Computed: true, Description: f.description,
				NestedObject: dschema.NestedAttributeObject{Attributes: dataAttributes(f.fields)},
			}
		}
	}
	return m
}

// stringValidators are the validators of a string's schema: enum, excluded values, pattern and length.
func (f field) stringValidators() []validator.String {
	var v []validator.String
	if len(f.enum) > 0 {
		v = append(v, stringvalidator.OneOf(f.enum...))
	}
	if len(f.not) > 0 {
		v = append(v, stringvalidator.NoneOf(f.not...))
	}
	if f.pattern != "" {
		v = append(v, stringvalidator.RegexMatches(regexp.MustCompile(f.pattern), "the pattern "+f.pattern))
	}
	switch {
	case f.minLength > 0 && f.maxLength > 0:
		v = append(v, stringvalidator.UTF8LengthBetween(f.minLength, f.maxLength))
	case f.minLength > 0:
		v = append(v, stringvalidator.UTF8LengthAtLeast(f.minLength))
	case f.maxLength > 0:
		v = append(v, stringvalidator.UTF8LengthAtMost(f.maxLength))
	}
	return v
}

// intValidators are the minimum and the maximum of an integer's schema.
func (f field) intValidators() []validator.Int64 {
	switch {
	case f.min != nil && f.max != nil:
		return []validator.Int64{int64validator.Between(*f.min, *f.max)}
	case f.min != nil:
		return []validator.Int64{int64validator.AtLeast(*f.min)}
	case f.max != nil:
		return []validator.Int64{int64validator.AtMost(*f.max)}
	}
	return nil
}

// listValidators are the item count, uniqueness and the items' own validators of an array's schema.
func (f field) listValidators() []validator.List {
	var v []validator.List
	switch {
	case f.minItems > 0 && f.maxItems > 0:
		v = append(v, listvalidator.SizeBetween(f.minItems, f.maxItems))
	case f.minItems > 0:
		v = append(v, listvalidator.SizeAtLeast(f.minItems))
	case f.maxItems > 0:
		v = append(v, listvalidator.SizeAtMost(f.maxItems))
	}
	if f.unique {
		v = append(v, listvalidator.UniqueValues())
	}
	if f.item != nil {
		if iv := f.item.stringValidators(); len(iv) > 0 {
			v = append(v, listvalidator.ValueStringsAre(iv...))
		}
	}
	return v
}
