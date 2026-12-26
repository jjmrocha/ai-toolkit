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

// ObjectBuilder builds the JSON Schema of a tool's parameters. Each method adds
// a field and returns the builder, so calls can be chained. Then
// [ObjectBuilder.Build] returns the schema. Objects can be nested to any depth.
// The zero value is an empty builder, ready to use.
//
// In every method, desc describes the field to the model, and required marks it
// as required.
type ObjectBuilder struct {
	fields []field
}

// NewObjectBuilder returns an empty [ObjectBuilder].
func NewObjectBuilder() *ObjectBuilder {
	return &ObjectBuilder{}
}

// String adds a string field.
func (b *ObjectBuilder) String(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, scalar(typeString, desc))
}

// Integer adds an integer field.
func (b *ObjectBuilder) Integer(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, scalar(typeInteger, desc))
}

// Number adds a number field, which accepts decimals.
func (b *ObjectBuilder) Number(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, scalar(typeNumber, desc))
}

// Boolean adds a boolean field.
func (b *ObjectBuilder) Boolean(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, scalar(typeBoolean, desc))
}

// Object adds an object field with the fields in spec.
func (b *ObjectBuilder) Object(name string, desc string, required bool, spec *ObjectBuilder) *ObjectBuilder {
	s := spec.Build()
	s[keyDescription] = desc

	return b.add(name, required, s)
}

// ArrayOfStrings adds a field that is an array of strings.
func (b *ObjectBuilder) ArrayOfStrings(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, map[string]any{keyType: typeString}))
}

// ArrayOfIntegers adds a field that is an array of integers.
func (b *ObjectBuilder) ArrayOfIntegers(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, map[string]any{keyType: typeInteger}))
}

// ArrayOfNumbers adds a field that is an array of numbers.
func (b *ObjectBuilder) ArrayOfNumbers(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, map[string]any{keyType: typeNumber}))
}

// ArrayOfBooleans adds a field that is an array of booleans.
func (b *ObjectBuilder) ArrayOfBooleans(name string, desc string, required bool) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, map[string]any{keyType: typeBoolean}))
}

// ArrayOfObjects adds a field that is an array of objects with the fields in
// spec.
func (b *ObjectBuilder) ArrayOfObjects(name string, desc string, required bool, spec *ObjectBuilder) *ObjectBuilder {
	return b.add(name, required, arrayOf(desc, spec.Build()))
}

// Build returns the schema, for llm.Tool.Schema. Each call returns a new map.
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
