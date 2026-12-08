# gemini-decision (Go)

A small Go client for Google's **Gemini Decisions API** (`gemini-decision-1`).
It asks typed questions about text, image, audio, video or PDF input and returns
calibrated probabilities (no generated text, 0 output tokens).

Source: https://aistudio.google.com/docs/models/gemini-decision-1 and
https://aistudio.google.com/docs/decisions-api (read 2026-12-08).

## Setup

```sh
export GEMINI_KEY=...   # or GEMINI_API_KEY / GOOGLE_API_KEY
go run ./gemini-decision/examples/basic
```

The key is never hardcoded. `WithAPIKey` is there if you load it from elsewhere.

## Use

```go
import decision "github.com/aveclatech/stilyova/gemini-decision"
```

```go
c, _ := decision.NewClient()

// One question
a, err := c.Ask(ctx, decision.YesNo("Is this spam?"), decision.Text(msg))
if a.Yes() { ... }       // a.Prob() is P(yes), 0.01 to 0.99

// Many questions over one shared input (input is billed once)
resp, err := c.Decide(ctx, decision.Request{
    Input: []decision.Content{
        decision.Text("Customer photo for return #8821."),
        decision.Image(jpegBytes, "image/jpeg").WithResolution(decision.ResolutionLow),
    },
    Questions: map[string]decision.Question{
        "is_damaged": decision.YesNo("Is the item damaged?"),
        "queue":      decision.Choice("Route to which queue?", map[string]string{"returns": "", "billing": "", "other": ""}),
        "severity":   decision.Score("How severe is the damage?", "none", "minor", "major"),
    },
})
resp.Answers["queue"].Choice          // top option
resp.Answers["severity"].Value()      // weighted level index, e.g. 1.6
```

Errors from the API come back as `*decision.APIError`; `IsSafetyBlock()` tells
you when input was blocked by a safety filter.

## Assumptions to check against a live call

- Error body is assumed to be `{"error":{"code":"safety","message":"..."}}`.
  The parser also handles Google's usual numeric-code shape.
- `instructions` is sent as a plain string. The API also accepts text content
  blocks there; that isn't exposed yet.
- Document `processing` options are passed through as raw JSON, because the
  docs only partly describe them.
- The yes/no type is spelled `"noul"` on the wire, as on the docs page.
