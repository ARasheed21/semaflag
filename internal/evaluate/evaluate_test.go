package evaluate

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"
)

type sharedCases struct {
	Buckets []struct {
		Salt   string `json:"salt"`
		Key    string `json:"key"`
		Bucket int    `json:"bucket"`
	} `json:"buckets"`
	Decisions []struct {
		Name       string         `json:"name"`
		Flag       *Flag          `json:"flag"`
		WantType   ValueType      `json:"want_type"`
		Key        string         `json:"key"`
		Attributes map[string]any `json:"attributes"`
		Variant    string         `json:"variant"` // null in the file means "use the code's default"
		Reason     Reason         `json:"reason"`
	} `json:"decisions"`
}

func loadSharedCases(t *testing.T) sharedCases {
	t.Helper()
	data, err := os.ReadFile("../../testdata/evaluation.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases sharedCases
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Buckets) == 0 || len(cases.Decisions) == 0 {
		t.Fatal("the shared cases are empty")
	}
	return cases
}

func TestSharedDecisions(t *testing.T) {
	for _, tt := range loadSharedCases(t).Decisions {
		t.Run(tt.Name, func(t *testing.T) {
			got := Decide(tt.Flag, tt.WantType, Person{Key: tt.Key, Attributes: tt.Attributes})
			want := Decision{Variant: tt.Variant, Reason: tt.Reason}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestSharedBuckets(t *testing.T) {
	for _, tt := range loadSharedCases(t).Buckets {
		if got := Bucket(tt.Salt, tt.Key); got != tt.Bucket {
			t.Errorf("Bucket(%q, %q) = %d, want %d", tt.Salt, tt.Key, got, tt.Bucket)
		}
	}
}

func rolloutFlag(salt string, basisPoints int) *Flag {
	return &Flag{
		Type:    Boolean,
		Enabled: true,
		Salt:    salt,
		Settings: Settings{
			OffVariant: "off",
			Variants:   map[string]json.RawMessage{"on": json.RawMessage("true"), "off": json.RawMessage("false")},
			Default:    Serve{Rollout: &Rollout{Variant: "on", BasisPoints: basisPoints, Otherwise: "off"}},
		},
	}
}

// PRD requirement R3.
func TestRolloutIsFairAndOnlyGrows(t *testing.T) {
	const people = 100_000
	random := rand.New(rand.NewPCG(1, 2)) // fixed seed, so a failure repeats
	for _, salt := range []string{"s1", "k7Qm2xVb", "another"} {
		t.Run(salt, func(t *testing.T) {
			at10, at30 := rolloutFlag(salt, 1000), rolloutFlag(salt, 3000)
			in10, lost := 0, 0
			for range people {
				person := Person{Key: strconv.FormatUint(random.Uint64(), 16)}
				if Decide(at10, Boolean, person).Variant != "on" {
					continue
				}
				in10++
				if Decide(at30, Boolean, person).Variant != "on" {
					lost++
				}
			}
			if share := float64(in10) / people; share < 0.095 || share > 0.105 {
				t.Errorf("a 10%% rollout reached %.2f%%", share*100)
			}
			if lost != 0 {
				t.Errorf("%d people lost the feature when the rollout grew", lost)
			}
		})
	}
}

// Two flags at 10% must not pick the same people.
func TestSaltsDivideDifferently(t *testing.T) {
	both := 0
	for i := range 100_000 {
		key := strconv.Itoa(i)
		if Bucket("s1", key) < 1000 && Bucket("s2", key) < 1000 {
			both++
		}
	}
	// Independent flags overlap in about 1% of people, not 10%.
	if both < 800 || both > 1200 {
		t.Errorf("%d of 100,000 people are in both rollouts, want about 1,000", both)
	}
}

// The largest flag the PRD's original limits allow: 50 rules, 10 conditions.
func BenchmarkDecideLargestFlag(b *testing.B) {
	flag := rolloutFlag("s1", 5000)
	attributes := map[string]any{}
	for i := range 10 {
		attributes["a"+strconv.Itoa(i)] = "yes"
	}
	for range 50 {
		rule := Rule{Serve: Serve{Variant: "on"}}
		for i := range 10 {
			value := "yes"
			if i == 9 {
				value = "no" // fails on the last condition, the slowest path
			}
			rule.Conditions = append(rule.Conditions,
				Condition{Attribute: "a" + strconv.Itoa(i), Operator: Equal, Values: []any{value}})
		}
		flag.Rules = append(flag.Rules, rule)
	}
	person := Person{Key: "user-1", Attributes: attributes}
	if got := Decide(flag, Boolean, person).Reason; got != Split {
		b.Fatalf("the benchmark takes the wrong path: %s", got)
	}
	for b.Loop() {
		Decide(flag, Boolean, person)
	}
}
