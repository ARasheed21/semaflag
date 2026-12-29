// Package evaluate decides what a flag answers for one person.
//
// It uses no database, network, clock or random numbers: the same flag and the
// same person always give the same answer. Every SDK must decide identically,
// so the shared cases in testdata/evaluation.json are the reference.
package evaluate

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
	Salt       string         `json:"salt"`
	OffVariant string         `json:"off_variant"`
	Variants   map[string]any `json:"variants"`
	Rules      []Rule         `json:"rules"`
	Default    Serve          `json:"default"`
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

// understood reports whether this version knows how to decide the whole flag.
// It checks every rule, not only the ones reached for one person, so a flag
// never works for some people and fails for others.
func (f *Flag) understood() bool {
	if !f.has(f.OffVariant) || !f.serves(f.Default) {
		return false
	}
	for _, rule := range f.Rules {
		if len(rule.Conditions) == 0 || !f.serves(rule.Serve) {
			return false
		}
		for _, condition := range rule.Conditions {
			if !condition.understood() {
				return false
			}
		}
	}
	return true
}

func (f *Flag) has(variant string) bool {
	_, ok := f.Variants[variant]
	return ok
}

func (f *Flag) serves(s Serve) bool {
	if s.Rollout == nil {
		return f.has(s.Variant)
	}
	r := s.Rollout
	return s.Variant == "" &&
		f.has(r.Variant) && f.has(r.Otherwise) &&
		r.BasisPoints >= 0 && r.BasisPoints <= bucketCount
}

func (c Condition) understood() bool {
	if len(c.Values) == 0 {
		return false
	}
	switch c.Operator {
	case Equal, NotEqual:
		return len(c.Values) == 1 && (isText(c.Values[0]) || isBool(c.Values[0]))
	case In, NotIn:
		for _, value := range c.Values {
			if !isText(value) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func isText(value any) bool {
	_, ok := value.(string)
	return ok
}

func isBool(value any) bool {
	_, ok := value.(bool)
	return ok
}
