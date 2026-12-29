// Package evaluate decides what a flag answers for one person.
//
// It uses no database, network, clock or random numbers: the same flag and the
// same person always give the same answer. Every SDK must decide identically,
// so the shared cases in testdata/evaluation.json are the reference.
package evaluate

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ValueType is the kind of value a flag gives.
type ValueType string

const (
	Boolean ValueType = "boolean"
	String  ValueType = "string"
	JSON    ValueType = "json"
)

// Operator says how a condition compares an attribute with its values.
type Operator string

const (
	Equal    Operator = "EQ"
	NotEqual Operator = "NEQ"
	In       Operator = "IN"
	NotIn    Operator = "NOT_IN"
)

// Flag is one flag's settings in one environment.
type Flag struct {
	Type    ValueType `json:"type"`
	Enabled bool      `json:"enabled"`
	// Salt is random text that gives each flag its own order of people.
	Salt string `json:"salt"`
	Settings
}

// Settings are the parts of a flag that people edit.
type Settings struct {
	OffVariant string `json:"off_variant"`
	// Variants keeps each value exactly as it was written, because reading it
	// as a Go number would change very large ones.
	Variants map[string]json.RawMessage `json:"variants"`
	Rules    []Rule                     `json:"rules"`
	Default  Serve                      `json:"default"`
}

// Rule serves something to the people who match all of its conditions.
type Rule struct {
	ID         string      `json:"id"`
	Conditions []Condition `json:"conditions"`
	Serve      Serve       `json:"serve"`
}

// Condition compares one attribute with text or true/false values.
type Condition struct {
	Attribute string   `json:"attribute"`
	Operator  Operator `json:"operator"`
	Values    []any    `json:"values"`
}

// Serve gives either one variant or a percentage rollout, never both.
type Serve struct {
	Variant string   `json:"variant,omitempty"`
	Rollout *Rollout `json:"rollout,omitempty"`
}

// Rollout gives Variant to a share of people and Otherwise to everyone else.
type Rollout struct {
	Variant string `json:"variant"`
	// BasisPoints is the share in hundredths of a percent: 1000 is 10%.
	BasisPoints int    `json:"basis_points"`
	Otherwise   string `json:"otherwise"`
}

// Validate says what is wrong with the settings, or returns nil if this version
// knows how to decide all of them. It checks every rule, not only the ones
// reached for one person, so a flag never works for some and fails for others.
func (s *Settings) Validate() error {
	if !s.has(s.OffVariant) {
		return fmt.Errorf("the off variant %q does not exist", s.OffVariant)
	}
	for i, rule := range s.Rules {
		if len(rule.Conditions) == 0 {
			return fmt.Errorf("rule %d has no conditions", i+1)
		}
		for _, condition := range rule.Conditions {
			if err := condition.validate(); err != nil {
				return fmt.Errorf("rule %d: %w", i+1, err)
			}
		}
		if err := s.validateServe(rule.Serve); err != nil {
			return fmt.Errorf("rule %d: %w", i+1, err)
		}
	}
	if err := s.validateServe(s.Default); err != nil {
		return fmt.Errorf("default: %w", err)
	}
	return nil
}

func (s *Settings) has(variant string) bool {
	_, ok := s.Variants[variant]
	return ok
}

func (s *Settings) validateServe(serve Serve) error {
	if serve.Rollout == nil {
		if !s.has(serve.Variant) {
			return fmt.Errorf("the variant %q does not exist", serve.Variant)
		}
		return nil
	}
	rollout := serve.Rollout
	switch {
	case serve.Variant != "":
		return errors.New("choose a variant or a rollout, not both")
	case !s.has(rollout.Variant):
		return fmt.Errorf("the variant %q does not exist", rollout.Variant)
	case !s.has(rollout.Otherwise):
		return fmt.Errorf("the variant %q does not exist", rollout.Otherwise)
	case rollout.BasisPoints < 0 || rollout.BasisPoints > bucketCount:
		return errors.New("a rollout must be between 0% and 100%")
	}
	return nil
}

func (c Condition) validate() error {
	switch c.Operator {
	case Equal, NotEqual:
		if len(c.Values) != 1 || !isText(c.Values[0]) && !isBool(c.Values[0]) {
			return fmt.Errorf("%s needs one text or true/false value", c.Operator)
		}
	case In, NotIn:
		if len(c.Values) == 0 {
			return fmt.Errorf("%s needs at least one value", c.Operator)
		}
		for _, value := range c.Values {
			if !isText(value) {
				return fmt.Errorf("%s compares text only", c.Operator)
			}
		}
	default:
		return fmt.Errorf("unknown operator %q", c.Operator)
	}
	return nil
}

func isText(value any) bool {
	_, ok := value.(string)
	return ok
}

func isBool(value any) bool {
	_, ok := value.(bool)
	return ok
}
