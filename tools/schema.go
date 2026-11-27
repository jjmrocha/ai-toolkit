package tools

const (
	keyType        = "type"
	keyDescription = "description"
	keyItems       = "items"
	typeString     = "string"
	typeInteger    = "integer"
	typeNumber     = "number"
	typeBoolean    = "boolean"
	typeObject     = "object"
	typeArray      = "array"
)

type field struct {
	name     string
	spec     map[string]any
	required bool
}

// ObjectBuilder builds the JSON Schema of a tool's parameters. Each field method
// returns the builder for chaining, and [ObjectBuilder.Build] returns the map
// for llm.Tool.Schema. Nested objects and arrays of objects take their own
// ObjectBuilder, so schemas nest to any depth.
//
// The zero value is an empty builder, the same as [NewObjectBuilder] returns.
type ObjectBuilder struct {
	fields []field
}

// NewObjectBuilder returns an empty [ObjectBuilder].
func NewObjectBuilder() *ObjectBuilder {
	return &ObjectBuilder{}
}

// String adds a string field named name. desc documents the field for the
// model; required marks it as a required property.
func (b *ObjectBuilder) String(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, scalar(typeString, desc))
}

// Integer adds an integer field named name (JSON Schema type "integer").
func (b *ObjectBuilder) Integer(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, scalar(typeInteger, desc))
}

// Number adds a floating-point field named name (JSON Schema type "number").
func (b *ObjectBuilder) Number(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, scalar(typeNumber, desc))
}

// Boolean adds a boolean field named name.
func (b *ObjectBuilder) Boolean(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, scalar(typeBoolean, desc))
}

// Object adds an object field named name whose properties, required ones
// included, come from spec.
func (b *ObjectBuilder) Object(name string, desc string, required bool, spec *ObjectBuilder) *ObjectBuilder {
	s := spec.Build()
	s[keyDescription] = desc

	return b.add(name, required, s)
}

// ArrayOfStrings adds a field named name that is an array of strings.
func (b *ObjectBuilder) ArrayOfStrings(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, map[string]any{keyType: typeString}))
}

// ArrayOfIntegers adds a field named name that is an array of integers.
func (b *ObjectBuilder) ArrayOfIntegers(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, map[string]any{keyType: typeInteger}))
}

// ArrayOfNumbers adds a field named name that is an array of numbers.
func (b *ObjectBuilder) ArrayOfNumbers(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, map[string]any{keyType: typeNumber}))
}

// ArrayOfBooleans adds a field named name that is an array of booleans.
func (b *ObjectBuilder) ArrayOfBooleans(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, map[string]any{keyType: typeBoolean}))
}

// ArrayOfObjects adds a field named name that is an array of objects described
// by spec.
func (b *ObjectBuilder) ArrayOfObjects(name string, desc string, required bool, spec *ObjectBuilder) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, spec.Build()))
}

// Build returns the schema as {"type":"object","properties":{...},
// "required":[...]}, for llm.Tool.Schema. "required" is left out when no field
// is required. Each call returns a new map.
func (b *ObjectBuilder) Build() map[string]any {
	fields := make(map[string]any)

	var required []string

	for _, f := range b.fields {
		fields[f.name] = f.spec

		if f.required {
			required = append(required, f.name)
		}
	}

	schema := map[string]any{
		keyType:      typeObject,
		"properties": fields,
	}

	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

func (b *ObjectBuilder) add(name string, required bool, spec map[string]any) *ObjectBuilder {
	f := field{
		name:     name,
		spec:     spec,
		required: required,
	}
	b.fields = append(b.fields, f)

	return b
}

func scalar(typeName string, desc string) map[string]any {
	return map[string]any{
		keyType:        typeName,
		keyDescription: desc,
	}
}

func arrayOf(desc string, items map[string]any) map[string]any {
	return map[string]any{
		keyType:        typeArray,
		keyDescription: desc,
		keyItems:       items,
	}
}
