package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ARasheed21/semaflag/internal/evaluate"
)

// Limits keep one flag from making every application's copy of the rules large.
const (
	maxSettingsBytes  = 64 * 1024
	maxVariants       = 20
	maxRules          = 50
	maxConditions     = 10
	maxValuesPerCheck = 1000
)

// InvalidError explains why settings were refused. The text is safe to show to
// the person who sent them.
type InvalidError struct{ Reason string }

func (e *InvalidError) Error() string { return "invalid flag: " + e.Reason }

func invalid(format string, args ...any) error {
	return &InvalidError{Reason: fmt.Sprintf(format, args...)}
}

// validate is stricter than the check made while deciding: it also refuses
// settings that would work but should never be saved.
func validate(valueType evaluate.ValueType, settings *evaluate.Settings) error {
	if err := settings.Validate(); err != nil {
		return invalid("%s", err)
	}
	if len(settings.Variants) > maxVariants {
		return invalid("more than %d variants", maxVariants)
	}
	for name, value := range settings.Variants {
		if !hasType(value, valueType) {
			return invalid("the value of variant %q is not of type %s", name, valueType)
		}
	}
	if len(settings.Rules) > maxRules {
		return invalid("more than %d rules", maxRules)
	}
	ids := make(map[string]bool, len(settings.Rules))
	for i, rule := range settings.Rules {
		if rule.ID == "" || ids[rule.ID] {
			return invalid("rule %d needs an id that no other rule has", i+1)
		}
		ids[rule.ID] = true
		if len(rule.Conditions) > maxConditions {
			return invalid("rule %d has more than %d conditions", i+1, maxConditions)
		}
		for _, condition := range rule.Conditions {
			if err := validateCondition(condition); err != nil {
				return invalid("rule %d: %s", i+1, err)
			}
		}
	}
	return nil
}

func validateCondition(condition evaluate.Condition) error {
	if condition.Attribute == "" {
		return fmt.Errorf("a condition needs an attribute")
	}
	if len(condition.Values) > maxValuesPerCheck {
		return fmt.Errorf("a condition has more than %d values", maxValuesPerCheck)
	}
	for _, value := range condition.Values {
		// The history can never be deleted, so an email address in it could
		// never be removed.
		if text, ok := value.(string); ok && strings.Contains(text, "@") {
			return fmt.Errorf("a value contains @. Use IDs, never email addresses")
		}
	}
	return nil
}

func hasType(value json.RawMessage, want evaluate.ValueType) bool {
	value = bytes.TrimSpace(value)
	if !json.Valid(value) {
		return false
	}
	switch want {
	case evaluate.Boolean:
		return string(value) == "true" || string(value) == "false"
	case evaluate.String:
		return value[0] == '"'
	case evaluate.JSON:
		return value[0] == '{' || value[0] == '['
	default:
		return false
	}
}
