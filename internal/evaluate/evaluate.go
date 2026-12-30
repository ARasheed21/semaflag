package evaluate

import (
	"crypto/sha256"
	"encoding/binary"
)

// bucketCount is how many groups people are divided into. With 10,000, one
// group is a hundredth of a percent.
const bucketCount = 10_000

// Reason says why a decision came out the way it did.
type Reason string

const (
	FlagNotFound        Reason = "FLAG_NOT_FOUND"
	TypeMismatch        Reason = "TYPE_MISMATCH"
	Disabled            Reason = "DISABLED"
	TargetingMatch      Reason = "TARGETING_MATCH"
	Split               Reason = "SPLIT"
	TargetingKeyMissing Reason = "TARGETING_KEY_MISSING"
	Default             Reason = "DEFAULT"
)

// Person is who the decision is about.
type Person struct {
	// Key is a lasting ID, such as a provider ID. It decides percentages.
	Key string
	// Attributes are facts that rules can use. Only text and true/false match.
	Attributes map[string]any
}

// Decision is the variant to use. An empty Variant means the application must
// use the default in its own code.
type Decision struct {
	Variant string
	Reason  Reason
}

// Decide says which variant of the flag this person gets. Pass a nil flag when
// the flag does not exist. want is the type that the application's code expects.
func Decide(flag *Flag, want ValueType, person Person) Decision {
	switch {
	case flag == nil:
		return Decision{Reason: FlagNotFound}
	case flag.Type != want:
		return Decision{Reason: TypeMismatch}
	// This comes before Validate, so that a stop works even when a rule needs a
	// newer version than this one. The code's default could be on.
	case !flag.Enabled && flag.has(flag.OffVariant):
		return Decision{Variant: flag.OffVariant, Reason: Disabled}
	case flag.Validate() != nil:
		return Decision{Reason: FlagNotFound}
	}

	for _, rule := range flag.Rules {
		if rule.matches(person) {
			// The first match decides, even for people outside its percentage.
			return flag.serve(rule.Serve, person, TargetingMatch)
		}
	}
	return flag.serve(flag.Default, person, Default)
}

func (f *Flag) serve(s Serve, person Person, reason Reason) Decision {
	if s.Rollout == nil {
		return Decision{Variant: s.Variant, Reason: reason}
	}
	if person.Key == "" {
		// Without this, everyone with no ID would share one bucket and get the
		// feature together.
		return Decision{Variant: s.Rollout.Otherwise, Reason: TargetingKeyMissing}
	}
	if Bucket(f.Salt, person.Key) < s.Rollout.BasisPoints {
		return Decision{Variant: s.Rollout.Variant, Reason: Split}
	}
	return Decision{Variant: s.Rollout.Otherwise, Reason: Split}
}

// Bucket puts a person in one of 10,000 groups, always the same one for the
// same salt and key.
func Bucket(salt, key string) int {
	sum := sha256.Sum256([]byte("rollout:" + salt + ":" + key))
	return int(binary.BigEndian.Uint32(sum[:4]) % bucketCount)
}

func (r Rule) matches(person Person) bool {
	for _, condition := range r.Conditions {
		if !condition.matches(person.Attributes) {
			return false
		}
	}
	return true
}

func (c Condition) matches(attributes map[string]any) bool {
	actual, ok := attributes[c.Attribute]
	if !ok {
		// "Country is not US" must not match someone whose country is unknown.
		return false
	}
	found := false
	for _, value := range c.Values {
		if !sameType(value, actual) {
			return false
		}
		if value == actual {
			found = true
		}
	}
	if c.Operator == NotEqual || c.Operator == NotIn {
		return !found
	}
	return found
}

func sameType(a, b any) bool {
	return isText(a) && isText(b) || isBool(a) && isBool(b)
}
