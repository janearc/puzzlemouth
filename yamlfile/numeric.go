package yamlfile

import (
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"math/big"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Convert YAML numeric notation to a JSON number without rounding. When exact
// is supplied, set it to the rational value as well.
func exactNumber(node *yaml.Node, exact *big.Rat) (json.Number, error) {
	token := strings.ReplaceAll(node.Value, "_", "")
	if i, ok := new(big.Int).SetString(token, inferBase); ok {
		if exact != nil {
			exact.SetInt(i)
		}
		return json.Number(i.String()), nil
	}
	sign := ""
	if strings.HasPrefix(token, "-") {
		sign = "-"
	}
	token = strings.TrimPrefix(strings.TrimPrefix(token, "-"), "+")
	mantissa, exponent, _ := strings.Cut(strings.ToLower(token), "e")
	whole, fraction, _ := strings.Cut(mantissa, ".")
	whole = strings.TrimLeft(whole, "0")
	if whole == "" {
		whole = "0"
	}
	result := sign + whole
	if fraction != "" {
		result += "." + fraction
	}
	if exponent != "" {
		result += "e" + exponent
	}
	if exact == nil {
		exact = new(big.Rat)
	}
	_, ok := exact.SetString(result)
	if !ok || !jsonNumber(result) {
		return "", fmt.Errorf("line %d: %q is not a JSON-compatible number", node.Line, node.Value)
	}
	return json.Number(result), nil
}

// Decode has already checked the document and bounded alias expansion.
// Recover numeric leaves from their source tokens and format YAML timestamps as JSON strings.
func exactValues(node *yaml.Node, value any) (any, error) {
	if node.Kind == yaml.AliasNode {
		return exactValues(node.Alias, value)
	}
	switch x := value.(type) {
	case map[string]any:
		for i := first; i < len(node.Content); i += nodesPerEntry {
			key := node.Content[i].Value
			child, err := exactValues(node.Content[i+valueOffset], x[key])
			if err != nil {
				return nil, err
			}
			x[key] = child
		}
	case []any:
		for i, item := range x {
			child, err := exactValues(node.Content[i], item)
			if err != nil {
				return nil, err
			}
			x[i] = child
		}
	default:
		// yaml.v3 can resolve an unquoted decimal beyond float64 as a string.
		// Only plain, untagged JSON numbers qualify for numeric recovery.
		plainNumber := node.Style == plainStyle && node.ShortTag() == "!!str" && jsonNumber(node.Value)
		if plainNumber || node.ShortTag() == "!!float" || node.ShortTag() == "!!int" {
			return exactNumber(node, nil)
		}
		switch scalar := value.(type) {
		case nil, string, bool:
		case time.Time:
			stamp, err := scalar.MarshalText()
			return string(stamp), err
		default:
			return nil, fmt.Errorf("line %d: %v is not a JSON-compatible value", node.Line, value)
		}
	}
	return value, nil
}

// math/big defines base zero to infer the radix from the prefix.
const inferBase = 0 // defined by big.Int.SetString

// yaml.v3 represents a plain untagged scalar with no style bits set.
const plainStyle yaml.Style = 0 // defined by yaml.Style

// Check both the JSON token kind and its complete spelling before preserving the original digits.
func jsonNumber(text string) bool {
	value := jsontext.Value(text)
	return value.Kind() == jsontext.KindNumber && value.IsValid()
}
