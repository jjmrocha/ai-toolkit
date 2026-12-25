package tools

import "fmt"

// Arguments wraps the decoded arguments of a tool call (the map[string]any a
// [Handler] receives) with typed accessors. Each accessor returns
// [ErrFieldNotFound] or [ErrInvalidFieldType] instead of panicking. JSON
// numbers arrive as float64; the numeric accessors also accept int, so maps
// built in code work too.
type Arguments struct {
	data map[string]any
}

// NewArguments wraps data in an [Arguments] for typed field access.
func NewArguments(data map[string]any) *Arguments {
	return &Arguments{data: data}
}

// Exists reports whether the field named key is present.
func (a *Arguments) Exists(key string) bool {
	_, ok := a.data[key]

	return ok
}

// GetString returns the string field named key. It returns [ErrFieldNotFound]
// if the field is missing and [ErrInvalidFieldType] if it is not a string.
func (a *Arguments) GetString(key string) (string, error) {
	return value(a, key, as[string], typeString)
}

// GetOptionalString returns the field named key as [Arguments.GetString] does,
// or fallback when the field is missing or null. It returns
// [ErrInvalidFieldType] if the field has another value that is not a string.
func (a *Arguments) GetOptionalString(key string, fallback string) (string, error) {
	return optional(a, key, fallback, a.GetString)
}

// GetInt returns the field named key as an int. A float64 is truncated toward
// zero. It returns [ErrFieldNotFound] if the field is missing and
// [ErrInvalidFieldType] if it is neither an int nor a float64.
func (a *Arguments) GetInt(key string) (int, error) {
	return value(a, key, asInt, typeInteger)
}

// GetOptionalInt returns the field named key as [Arguments.GetInt] does, or
// fallback when the field is missing or null. It returns [ErrInvalidFieldType]
// if the field has another value that is neither an int nor a float64.
func (a *Arguments) GetOptionalInt(key string, fallback int) (int, error) {
	return optional(a, key, fallback, a.GetInt)
}

// GetFloat64 returns the field named key as a float64. An int is accepted and
// converted. It returns [ErrFieldNotFound] if the field is missing and
// [ErrInvalidFieldType] if it is neither a float64 nor an int.
func (a *Arguments) GetFloat64(key string) (float64, error) {
	return value(a, key, asFloat64, typeNumber)
}

// GetOptionalFloat64 returns the field named key as [Arguments.GetFloat64]
// does, or fallback when the field is missing or null. It returns
// [ErrInvalidFieldType] if the field has another value that is neither a float64
// nor an int.
func (a *Arguments) GetOptionalFloat64(key string, fallback float64) (float64, error) {
	return optional(a, key, fallback, a.GetFloat64)
}

// GetBool returns the bool field named key. It returns [ErrFieldNotFound] if
// the field is missing and [ErrInvalidFieldType] if it is not a bool.
func (a *Arguments) GetBool(key string) (bool, error) {
	return value(a, key, as[bool], typeBoolean)
}

// GetOptionalBool returns the field named key as [Arguments.GetBool] does, or
// fallback when the field is missing or null. It returns [ErrInvalidFieldType]
// if the field has another value that is not a bool.
func (a *Arguments) GetOptionalBool(key string, fallback bool) (bool, error) {
	return optional(a, key, fallback, a.GetBool)
}

// GetObject returns the object field named key as its own [Arguments]. It
// returns [ErrFieldNotFound] if the field is missing and [ErrInvalidFieldType]
// if it is not an object.
func (a *Arguments) GetObject(key string) (*Arguments, error) {
	return value(a, key, asObject, typeObject)
}

// GetArrayOfStrings returns the field named key as a []string. It returns
// [ErrFieldNotFound] if the field is missing and [ErrInvalidFieldType] if it is
// not an array or contains a non-string element.
func (a *Arguments) GetArrayOfStrings(key string) ([]string, error) {
	return array(a, key, as[string], typeString)
}

// GetOptionalArrayOfStrings returns the field named key as
// [Arguments.GetArrayOfStrings] does, or fallback when the field is missing or
// null. It returns [ErrInvalidFieldType] if the field has another value that is
// not an array or contains a non-string element.
func (a *Arguments) GetOptionalArrayOfStrings(key string, fallback []string) ([]string, error) {
	return optional(a, key, fallback, a.GetArrayOfStrings)
}

// GetArrayOfInts returns the field named key as a []int. Float64 elements are
// truncated toward zero. It returns [ErrFieldNotFound] if the field is missing
// and [ErrInvalidFieldType] if it is not an array or holds an element that is
// neither an int nor a float64.
func (a *Arguments) GetArrayOfInts(key string) ([]int, error) {
	return array(a, key, asInt, typeInteger)
}

// GetArrayOfFloat64s returns the field named key as a []float64. Int elements
// are converted. It returns [ErrFieldNotFound] if the field is missing and
// [ErrInvalidFieldType] if it is not an array or holds an element that is
// neither a float64 nor an int.
func (a *Arguments) GetArrayOfFloat64s(key string) ([]float64, error) {
	return array(a, key, asFloat64, typeNumber)
}

// GetArrayOfBools returns the field named key as a []bool. It returns
// [ErrFieldNotFound] if the field is missing and [ErrInvalidFieldType] if it is
// not an array or contains a non-bool element.
func (a *Arguments) GetArrayOfBools(key string) ([]bool, error) {
	return array(a, key, as[bool], typeBoolean)
}

// GetArrayOfObjects returns the field named key as one [Arguments] per object
// element. It returns [ErrFieldNotFound] if the field is missing and
// [ErrInvalidFieldType] if it is not an array or holds a non-object element.
func (a *Arguments) GetArrayOfObjects(key string) ([]*Arguments, error) {
	return array(a, key, asObject, typeObject)
}

func value[T any](a *Arguments, key string, convert func(any) (T, bool), typeName string) (T, error) {
	var zero T

	raw, ok := a.data[key]
	if !ok {
		return zero, fmt.Errorf("%w: %s", ErrFieldNotFound, key)
	}

	v, ok := convert(raw)
	if !ok {
		return zero, fmt.Errorf("%w: %s is not of type %s", ErrInvalidFieldType, key, typeName)
	}

	return v, nil
}

func array[T any](a *Arguments, key string, convert func(any) (T, bool), typeName string) ([]T, error) {
	items, err := value(a, key, as[[]any], typeArray)
	if err != nil {
		return nil, err
	}

	result := make([]T, len(items))
	for i, item := range items {
		v, ok := convert(item)
		if !ok {
			return nil, fmt.Errorf("%w: element %d of %s is not of type %s", ErrInvalidFieldType, i, key, typeName)
		}

		result[i] = v
	}

	return result, nil
}

func optional[T any](a *Arguments, key string, fallback T, get func(string) (T, error)) (T, error) {
	if a.data[key] == nil {
		return fallback, nil
	}

	return get(key)
}

func as[T any](v any) (T, bool) {
	t, ok := v.(T)

	return t, ok
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	default:
		return 0, false
	}
}

func asObject(v any) (*Arguments, bool) {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}

	return NewArguments(obj), true
}
