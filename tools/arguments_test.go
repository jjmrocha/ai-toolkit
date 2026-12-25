package tools

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExists(t *testing.T) {
	t.Run("reports a field that is present", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"city": "Lisbon"})
		// when
		result := args.Exists("city")
		// then
		assert.True(t, result)
	})

	t.Run("reports a field that is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"city": "Lisbon"})
		// when
		result := args.Exists("country")
		// then
		assert.False(t, result)
	})

	t.Run("reports a field holding a nil value", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"city": nil})
		// when
		result := args.Exists("city")
		// then
		assert.True(t, result)
	})

	t.Run("reports a field of a type the accessors reject", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"city": 42})
		// when
		result := args.Exists("city")
		// then
		assert.True(t, result)
	})

	t.Run("reports nothing present on empty arguments", func(t *testing.T) {
		// given
		args := NewArguments(nil)
		// when
		result := args.Exists("city")
		// then
		assert.False(t, result)
	})
}

func TestGetString(t *testing.T) {
	t.Run("returns the string value", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"city": "Lisbon"})
		// when
		result, err := args.GetString("city")
		// then
		require.NoError(t, err)
		assert.Equal(t, "Lisbon", result)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetString("city")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
		assert.EqualError(t, err, "missing required argument: city")
	})

	t.Run("errors when the field is not a string", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"city": 42})
		// when
		_, err := args.GetString("city")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}

func TestGetOptionalString(t *testing.T) {
	t.Run("returns the value when the field is present", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": "Lisbon"})
		// when
		result, err := args.GetOptionalString("field", "Porto")
		// then
		require.NoError(t, err)
		expected := "Lisbon"
		assert.Equal(t, expected, result)
	})

	t.Run("returns the fallback when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		result, err := args.GetOptionalString("field", "Porto")
		// then
		require.NoError(t, err)
		expected := "Porto"
		assert.Equal(t, expected, result)
	})

	t.Run("errors when the field has another type", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": 42})
		// when
		_, err := args.GetOptionalString("field", "Porto")
		// then
		require.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("returns the fallback for a null field", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": nil})
		expected := "Lisbon"
		// when
		result, err := args.GetOptionalString("field", expected)
		// then
		assert.NoError(t, err)
		assert.Equal(t, expected, result)
	})
}

func TestGetInt(t *testing.T) {
	t.Run("returns an int value", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"n": 7})
		// when
		result, err := args.GetInt("n")
		// then
		require.NoError(t, err)
		assert.Equal(t, 7, result)
	})

	t.Run("accepts a float64 and truncates toward zero", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"pos": 3.9, "neg": -3.9})
		// when
		pos, errPos := args.GetInt("pos")
		neg, errNeg := args.GetInt("neg")
		// then
		require.NoError(t, errPos)
		require.NoError(t, errNeg)
		assert.Equal(t, 3, pos)
		assert.Equal(t, -3, neg)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetInt("n")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
	})

	t.Run("errors when the field is neither int nor float64", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"n": "7"})
		// when
		_, err := args.GetInt("n")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}

func TestGetOptionalInt(t *testing.T) {
	t.Run("returns the value when the field is present", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": 7})
		// when
		result, err := args.GetOptionalInt("field", 3)
		// then
		require.NoError(t, err)
		expected := 7
		assert.Equal(t, expected, result)
	})

	t.Run("returns the fallback when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		result, err := args.GetOptionalInt("field", 3)
		// then
		require.NoError(t, err)
		expected := 3
		assert.Equal(t, expected, result)
	})

	t.Run("errors when the field has another type", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": "seven"})
		// when
		_, err := args.GetOptionalInt("field", 3)
		// then
		require.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("returns the fallback for a null field", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": nil})
		expected := 7
		// when
		result, err := args.GetOptionalInt("field", expected)
		// then
		assert.NoError(t, err)
		assert.Equal(t, expected, result)
	})
}

func TestGetFloat64(t *testing.T) {
	t.Run("returns a float64 value", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"x": 2.5})
		// when
		result, err := args.GetFloat64("x")
		// then
		require.NoError(t, err)
		assert.Equal(t, 2.5, result)
	})

	t.Run("accepts an int and converts it", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"x": 4})
		// when
		result, err := args.GetFloat64("x")
		// then
		require.NoError(t, err)
		assert.Equal(t, 4.0, result)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetFloat64("x")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
	})

	t.Run("errors when the field is neither float64 nor int", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"x": "2.5"})
		// when
		_, err := args.GetFloat64("x")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}

func TestGetOptionalFloat64(t *testing.T) {
	t.Run("returns the value when the field is present", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": 2.5})
		// when
		result, err := args.GetOptionalFloat64("field", 1.5)
		// then
		require.NoError(t, err)
		expected := 2.5
		assert.Equal(t, expected, result)
	})

	t.Run("returns the fallback when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		result, err := args.GetOptionalFloat64("field", 1.5)
		// then
		require.NoError(t, err)
		expected := 1.5
		assert.Equal(t, expected, result)
	})

	t.Run("errors when the field has another type", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": "two"})
		// when
		_, err := args.GetOptionalFloat64("field", 1.5)
		// then
		require.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("returns the fallback for a null field", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": nil})
		expected := 1.5
		// when
		result, err := args.GetOptionalFloat64("field", expected)
		// then
		assert.NoError(t, err)
		assert.Equal(t, expected, result)
	})
}

func TestGetBool(t *testing.T) {
	t.Run("returns the bool value", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"ok": true})
		// when
		result, err := args.GetBool("ok")
		// then
		require.NoError(t, err)
		assert.True(t, result)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetBool("ok")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
	})

	t.Run("errors when the field is not a bool", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"ok": "true"})
		// when
		_, err := args.GetBool("ok")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}

func TestGetOptionalBool(t *testing.T) {
	t.Run("returns the value when the field is present", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": false})
		// when
		result, err := args.GetOptionalBool("field", true)
		// then
		require.NoError(t, err)
		expected := false
		assert.Equal(t, expected, result)
	})

	t.Run("returns the fallback when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		result, err := args.GetOptionalBool("field", true)
		// then
		require.NoError(t, err)
		expected := true
		assert.Equal(t, expected, result)
	})

	t.Run("errors when the field has another type", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": "yes"})
		// when
		_, err := args.GetOptionalBool("field", true)
		// then
		require.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("returns the fallback for a null field", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": nil})
		expected := true
		// when
		result, err := args.GetOptionalBool("field", expected)
		// then
		assert.NoError(t, err)
		assert.Equal(t, expected, result)
	})
}

func TestGetObject(t *testing.T) {
	t.Run("returns a nested Arguments that reads inner fields", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{
			"address": map[string]any{"city": "Porto"},
		})
		// when
		obj, err := args.GetObject("address")
		// then
		require.NoError(t, err)
		city, err := obj.GetString("city")
		require.NoError(t, err)
		assert.Equal(t, "Porto", city)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetObject("address")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
	})

	t.Run("errors when the field is not an object", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"address": "Porto"})
		// when
		_, err := args.GetObject("address")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}

func TestGetArrayOfStrings(t *testing.T) {
	t.Run("returns the string slice", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"tags": []any{"a", "b"}})
		// when
		result, err := args.GetArrayOfStrings("tags")
		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"a", "b"}, result)
	})

	t.Run("returns an empty slice for an empty array", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"tags": []any{}})
		// when
		result, err := args.GetArrayOfStrings("tags")
		// then
		require.NoError(t, err)
		assert.Empty(t, result)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetArrayOfStrings("tags")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
	})

	t.Run("errors when the field is not an array", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"tags": "a"})
		// when
		_, err := args.GetArrayOfStrings("tags")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("errors on a non-string element", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"tags": []any{"a", 1}})
		// when
		_, err := args.GetArrayOfStrings("tags")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}

func TestGetOptionalArrayOfStrings(t *testing.T) {
	t.Run("returns the value when the field is present", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"tags": []any{"a", "b"}})
		// when
		result, err := args.GetOptionalArrayOfStrings("tags", []string{"c"})
		// then
		require.NoError(t, err)
		expected := []string{"a", "b"}
		assert.Equal(t, expected, result)
	})

	t.Run("returns the fallback when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		result, err := args.GetOptionalArrayOfStrings("tags", []string{"c"})
		// then
		require.NoError(t, err)
		expected := []string{"c"}
		assert.Equal(t, expected, result)
	})

	t.Run("errors when the field has another type", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"tags": "a"})
		// when
		_, err := args.GetOptionalArrayOfStrings("tags", []string{"c"})
		// then
		require.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("returns the fallback for a null field", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"field": nil})
		expected := []string{"Lisbon"}
		// when
		result, err := args.GetOptionalArrayOfStrings("field", expected)
		// then
		assert.NoError(t, err)
		assert.Equal(t, expected, result)
	})
}

func TestGetArrayOfInts(t *testing.T) {
	t.Run("returns the int slice", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"ns": []any{1, 2, 3}})
		// when
		result, err := args.GetArrayOfInts("ns")
		// then
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2, 3}, result)
	})

	t.Run("accepts float64 elements and truncates them", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"ns": []any{1.0, 2.9, 3.2}})
		// when
		result, err := args.GetArrayOfInts("ns")
		// then
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2, 3}, result)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetArrayOfInts("ns")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
	})

	t.Run("errors when the field is not an array", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"ns": 1})
		// when
		_, err := args.GetArrayOfInts("ns")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("errors on a non-int element", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"ns": []any{1, "2"}})
		// when
		_, err := args.GetArrayOfInts("ns")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}

func TestGetArrayOfFloat64s(t *testing.T) {
	t.Run("returns the float64 slice", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"xs": []any{1.5, 2.5}})
		// when
		result, err := args.GetArrayOfFloat64s("xs")
		// then
		require.NoError(t, err)
		assert.Equal(t, []float64{1.5, 2.5}, result)
	})

	t.Run("accepts int elements by index, not by value", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"xs": []any{5, 6, 7}})
		// when
		result, err := args.GetArrayOfFloat64s("xs")
		// then
		require.NoError(t, err)
		assert.Equal(t, []float64{5, 6, 7}, result)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetArrayOfFloat64s("xs")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
	})

	t.Run("errors when the field is not an array", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"xs": 1.5})
		// when
		_, err := args.GetArrayOfFloat64s("xs")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("errors on a non-float64 element", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"xs": []any{1.5, "2.5"}})
		// when
		_, err := args.GetArrayOfFloat64s("xs")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}

func TestGetArrayOfBools(t *testing.T) {
	t.Run("returns the bool slice", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"flags": []any{true, false}})
		// when
		result, err := args.GetArrayOfBools("flags")
		// then
		require.NoError(t, err)
		assert.Equal(t, []bool{true, false}, result)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetArrayOfBools("flags")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
	})

	t.Run("errors when the field is not an array", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"flags": true})
		// when
		_, err := args.GetArrayOfBools("flags")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("errors on a non-bool element", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"flags": []any{true, "false"}})
		// when
		_, err := args.GetArrayOfBools("flags")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}

func TestGetArrayOfObjects(t *testing.T) {
	t.Run("returns nested Arguments for each element", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{
			"people": []any{
				map[string]any{"name": "Ana"},
				map[string]any{"name": "Rui"},
			},
		})
		// when
		result, err := args.GetArrayOfObjects("people")
		// then
		require.NoError(t, err)
		require.Len(t, result, 2)
		first, err := result[0].GetString("name")
		require.NoError(t, err)
		second, err := result[1].GetString("name")
		require.NoError(t, err)
		assert.Equal(t, "Ana", first)
		assert.Equal(t, "Rui", second)
	})

	t.Run("errors when the field is missing", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{})
		// when
		_, err := args.GetArrayOfObjects("people")
		// then
		assert.ErrorIs(t, err, ErrFieldNotFound)
	})

	t.Run("errors when the field is not an array", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"people": "Ana"})
		// when
		_, err := args.GetArrayOfObjects("people")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})

	t.Run("errors on a non-object element", func(t *testing.T) {
		// given
		args := NewArguments(map[string]any{"people": []any{"Ana"}})
		// when
		_, err := args.GetArrayOfObjects("people")
		// then
		assert.ErrorIs(t, err, ErrInvalidFieldType)
	})
}
