# Go notes 2: the decision core

This code answers one question: which value does this person get from this flag?
Read it in this order:

1. [`evaluate.go`](../../internal/evaluate/evaluate.go), from `Decide` down.
2. [`flag.go`](../../internal/evaluate/flag.go), the data that it works on.
3. [`testdata/evaluation.json`](../../testdata/evaluation.json), the cases that
   the Python SDK must also pass.

## One decision, step by step

1. Is the flag missing? The application uses the default in its own code.
2. Does the code expect another type? The same.
3. Is the flag off, and does its off value exist? Everyone gets that value.
4. Does it contain something this version does not understand? The application
   uses the default in its own code.
5. The first rule whose conditions all match decides.
6. If no rule matches, the flag's own default decides.

## New ideas, compared with what you know

| Go | Closest thing you know | The difference that matters |
| --- | --- | --- |
| `type Flag struct` | A Pydantic model or Dart class | Only data. It does not validate itself, so `Validate` does |
| `func (f *Flag) has(...)` | A method in a class | Written outside the type. `f` is what Python calls `self` |
| `*Flag`, `*Rollout` | A value that may be `None` or `null` | A pointer can be `nil`, which here means "there is none" |
| `any` | Python's `Any`, Java's `Object` | `value.(string)` asks whether it holds text, and answers with a second value, `ok` |
| `value, ok := someMap[key]` | `dict.get(key)` | `ok` separates "missing" from "present but empty" |
| `internal/` | A private package | The compiler stops other projects from importing it |
| Capital first letter | `public` in Java | `Decide` can be used from other packages, and `matches` cannot |

## Decisions worth questioning

- **A flag with one unknown part is refused as a whole.** Skipping only the
  unknown rule could give a feature to people that the rule was there to exclude.
  The cost is that one bad rule disables the whole flag.
- **A stopped flag is off even if its rules are not understood.** The rules are
  not needed to answer "off", and the default in the code may be on. The cost is
  that a broken rule can stay unnoticed until someone turns the flag on.
- **"Is not" does not match when the fact is missing.** "Country is not US" is
  false for someone whose country is unknown.
- **A matching rule is final.** Someone outside its percentage does not go on to
  later rules, so each person's answer has one clear cause.
- **`Decide` checks the whole flag every time it is on.** It is wasteful but
  simple. The slowest flag tested, with 50 rules of 10 conditions, takes about
  0.01 ms, and the target is 1 ms. Checking once, when rules arrive, is a possible later step.

## Try it

1. Run `go test ./internal/evaluate`.
2. In `serve`, change `<` to `<=` and run it again. Which cases fail, and why?
3. Add a case of your own to `testdata/evaluation.json`.
4. Measure the speed with `go test -bench . ./internal/evaluate`.
