// Run from the repo root: go run ./gemini-decision/examples/basic
// The key is read from GEMINI_API_KEY or GEMINI_KEY.
package main

import (
	"context"
	"fmt"
	"log"

	decision "github.com/aveclatech/stilyova/gemini-decision"
)

func main() {
	c, err := decision.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	resp, err := c.Decide(context.Background(), decision.Request{
		Input: []decision.Content{decision.Text("The mug arrived cracked and I want my money back.")},
		Questions: map[string]decision.Question{
			"is_damaged": decision.YesNo("Did the item arrive damaged?"),
			"queue": decision.Choice("Which support queue should handle this?", map[string]string{
				"returns": "Refunds, returns and damaged items",
				"billing": "Charges and invoices",
				"other":   "Anything else",
			}),
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	d := resp.Answers["is_damaged"]
	q := resp.Answers["queue"]
	fmt.Printf("damaged: P(yes)=%.2f\n", d.Prob())
	fmt.Printf("queue: %s (confidence %.2f)\n", q.Choice, q.Confidence)
	fmt.Printf("input tokens: %d\n", resp.Usage.TotalInputTokens)
}
