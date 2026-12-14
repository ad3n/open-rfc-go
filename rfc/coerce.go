// SPDX-License-Identifier: Apache-2.0

package rfc

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"strconv"

	"github.com/ad3n/open-rfc-go/internal/classicrfc"
	"github.com/ad3n/open-rfc-go/internal/metadata"
	"github.com/ad3n/open-rfc-go/internal/rfctypes"
)

// coerceParams converts loosely-typed input (as produced by JSON decoding —
// json.Number, float64, base64 strings, []any of objects) into the exact Go
// types the encoders expect, guided by the function interface. This lets callers
// pass JSON-native values (from a CLI or an MCP tool call) directly to Call.
// Unknown parameters are passed through so encodeCall can report them.
func coerceParams(iface metadata.RfcFunctionInterface, in Params, resolve structResolver, plan *layoutPlan) (Params, error) {
	byName := indexParams(iface)
	out := make(Params, len(in))
	for name, val := range in {
		p, ok := byName[name]
		if !ok {
			out[name] = val
			continue
		}
		// A recursive parameter has no flat layout to coerce against; walk the
		// type graph instead so nested objects and arrays reach the recursive
		// codec with the exact Go types it expects.
		if rp, ok := plan.lookup(name); ok {
			if val == nil {
				out[name] = nil
				continue
			}
			cv, err := coerceGraphParam(plan.graph, rp, val)
			if err != nil {
				return nil, fmt.Errorf("%w: %s: %w", ErrProtocol, name, err)
			}
			out[name] = cv
			continue
		}
		cv, err := coerceParamValue(p, val, resolve)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrProtocol, name, err)
		}
		out[name] = cv
	}
	return out, nil
}

func coerceParamValue(p classicrfc.FunintParameter, val any, resolve structResolver) (any, error) {
	if val == nil {
		return nil, nil
	}
	switch {
	// A TABLES parameter (class T) is a table even though its row EXID is a
	// structure (u/v) — check the class before the structure EXID.
	case p.ParameterClass == "T" || isTableExid(p.Exid):
		def, err := resolve(p.TableName)
		if err != nil {
			return nil, err
		}
		fields := indexStructureFields(def)
		switch rows := val.(type) {
		case []map[string]any:
			return coerceRows(fields, rows)
		case []any:
			return coerceRows(fields, rows)
		default:
			return nil, fmt.Errorf("%w: expects an array", ErrInvalidParameter)
		}
	case isStructureExid(p.Exid):
		def, err := resolve(p.TableName)
		if err != nil {
			return nil, err
		}
		return coerceStruct(indexStructureFields(def), val)
	}
	return coerceScalar(p.Exid, val)
}

func indexStructureFields(def rfctypes.RfcStructureDefinition) map[string]string {
	fields := make(map[string]string, len(def.Fields))
	for _, field := range def.Fields {
		fields[field.FieldName] = field.Exid
	}

	return fields
}

func coerceRows[T any](fields map[string]string, rows []T) ([]map[string]any, error) {
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		coerced, err := coerceStruct(fields, row)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i, err)
		}

		out[i] = coerced
	}

	return out, nil
}

func coerceStruct(fields map[string]string, val any) (map[string]any, error) {
	m, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: expects an object", ErrInvalidParameter)
	}

	if m == nil {
		return make(map[string]any), nil
	}

	var out map[string]any
	for key, original := range m {
		exid, ok := fields[key]
		if !ok {
			continue
		}

		converted, changed, err := convertScalar(exid, original)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}

		if !changed {
			continue
		}

		if out == nil {
			out = maps.Clone(m)
		}

		out[key] = converted
	}

	if out == nil {
		return m, nil
	}

	return out, nil
}

// coerceScalar converts JSON-native values to the types accepted by the wire codecs.
func coerceScalar(exid string, v any) (any, error) {
	result, _, err := convertScalar(exid, v)
	return result, err
}

func convertScalar(exid string, v any) (result any, changed bool, err error) {
	switch exid {
	case "I", "s", "b", "8":
		n, ok := toInt64(v)
		if !ok {
			return nil, false, fmt.Errorf("%w: expects an integer", ErrInvalidParameter)
		}

		minimum, maximum := int64(math.MinInt64), int64(math.MaxInt64)
		switch exid {
		case "I":
			minimum, maximum = math.MinInt32, math.MaxInt32
		case "s":
			minimum, maximum = math.MinInt16, math.MaxInt16
		case "b":
			minimum, maximum = 0, math.MaxUint8
		}

		if n < minimum || n > maximum {
			return nil, false, fmt.Errorf("%w: integer outside %d..%d", ErrInvalidParameter, minimum, maximum)
		}

		if _, ok := v.(int64); ok {
			return v, false, nil
		}

		return n, true, nil
	case "F", "a", "e":
		if _, ok := v.(float64); ok {
			return v, false, nil
		}

		f, ok := toFloat64(v)
		if !ok {
			return nil, false, fmt.Errorf("%w: expects a number", ErrInvalidParameter)
		}

		return f, true, nil
	case "P":
		switch t := v.(type) {
		case string:
			return v, false, nil
		case json.Number:
			return t.String(), true, nil
		case float64:
			return strconv.FormatFloat(t, 'f', -1, 64), true, nil
		}

		return fmt.Sprint(v), true, nil
	case "X", "y":
		switch t := v.(type) {
		case []byte:
			return v, false, nil
		case string:
			b, err := base64.StdEncoding.DecodeString(t)
			if err != nil {
				return nil, false, fmt.Errorf("%w: expects base64 for RAW/XSTRING: %v", ErrInvalidParameter, err)
			}

			return b, true, nil
		}

		return nil, false, fmt.Errorf("%w: expects base64 string or bytes", ErrInvalidParameter)
	}

	if _, ok := v.(string); ok {
		return v, false, nil
	}

	if n, ok := v.(json.Number); ok {
		return n.String(), true, nil
	}

	return fmt.Sprint(v), true, nil
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if n < -0x1p63 || n >= 0x1p63 || n != math.Trunc(n) {
			return 0, false
		}

		return int64(n), true
	}
	return 0, false
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func asSlice(v any) ([]any, error) {
	switch t := v.(type) {
	case []any:
		return t, nil
	case []map[string]any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = t[i]
		}
		return out, nil
	}
	return nil, fmt.Errorf("%w: expects an array", ErrInvalidParameter)
}
