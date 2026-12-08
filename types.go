package decision

import (
	"encoding/base64"
	"encoding/json"
)

// DefaultModel is the only published version of the model.
const DefaultModel = "gemini-decision-1"

// Question types as they appear on the wire.
// "noul" is the spelling the docs use for yes/no questions.
const (
	TypeYesNo  = "noul"
	TypeChoice = "choice"
	TypeScore  = "score"
)

// Content block types for Request.Input.
const (
	ContentText     = "text"
	ContentImage    = "image"
	ContentAudio    = "audio"
	ContentVideo    = "video"
	ContentDocument = "document"
)

// Resolution values for image, video and document blocks.
// ResolutionUltraHigh applies to images only.
const (
	ResolutionLow       = "low"
	ResolutionMedium    = "medium"
	ResolutionHigh      = "high"
	ResolutionUltraHigh = "ultra_high"
)

// Content is one input block. Set Data (base64) or URI, not both.
type Content struct {
	Type       string `json:"type"`
	Text       string `json:"text,omitempty"`
	Data       string `json:"data,omitempty"`
	URI        string `json:"uri,omitempty"`
	MimeType   string `json:"mime_type,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	// Processing is passed through as-is (documents only, e.g.
	// {"page_options": {...}}). The docs don't fully specify it, so it is raw.
	Processing json.RawMessage `json:"processing,omitempty"`
}

// Text returns a text block. Adjacent text blocks are joined with no separator.
func Text(s string) Content { return Content{Type: ContentText, Text: s} }

func inline(kind string, b []byte, mime string) Content {
	return Content{Type: kind, Data: base64.StdEncoding.EncodeToString(b), MimeType: mime}
}

func byURI(kind, uri, mime string) Content {
	return Content{Type: kind, URI: uri, MimeType: mime}
}

// Image, Audio, Video and PDF build inline (base64) blocks from raw bytes.
func Image(b []byte, mime string) Content { return inline(ContentImage, b, mime) }
func Audio(b []byte, mime string) Content { return inline(ContentAudio, b, mime) }
func Video(b []byte, mime string) Content { return inline(ContentVideo, b, mime) }
func PDF(b []byte) Content                { return inline(ContentDocument, b, "application/pdf") }

// ImageURI, AudioURI, VideoURI and PDFURI build blocks that point at a URI.
func ImageURI(uri, mime string) Content { return byURI(ContentImage, uri, mime) }
func AudioURI(uri, mime string) Content { return byURI(ContentAudio, uri, mime) }
func VideoURI(uri, mime string) Content { return byURI(ContentVideo, uri, mime) }
func PDFURI(uri string) Content         { return byURI(ContentDocument, uri, "application/pdf") }

// WithResolution returns a copy of c with the resolution set.
func (c Content) WithResolution(r string) Content { c.Resolution = r; return c }

// Question is one typed question. Use YesNo, Choice or Score to build it.
type Question struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
	// Criteria is *YesNoCriteria, map[string]string (choice) or []string (score).
	Criteria any `json:"criteria,omitempty"`
}

// YesNoCriteria optionally describes what true and false mean.
type YesNoCriteria struct {
	TrueDescription  string `json:"true_description,omitempty"`
	FalseDescription string `json:"false_description,omitempty"`
}

// YesNo asks a yes/no question. Answer.Prob holds P(yes), from 0.01 to 0.99.
func YesNo(instructions string) Question {
	return Question{Type: TypeYesNo, Instructions: instructions}
}

// YesNoDescribed is YesNo with descriptions of the true and false cases.
func YesNoDescribed(instructions, trueDesc, falseDesc string) Question {
	return Question{Type: TypeYesNo, Instructions: instructions,
		Criteria: &YesNoCriteria{TrueDescription: trueDesc, FalseDescription: falseDesc}}
}

// Choice asks the model to pick one of 2 to 255 options (key -> description;
// a description may be empty).
func Choice(instructions string, options map[string]string) Question {
	return Question{Type: TypeChoice, Instructions: instructions, Criteria: options}
}

// Score rates input on 2 to 255 non-empty levels, ordered lowest to highest.
func Score(instructions string, levels ...string) Question {
	return Question{Type: TypeScore, Instructions: instructions, Criteria: levels}
}

// Request is the body of POST /v1beta/decisions.
type Request struct {
	Model     string              `json:"model"`
	Input     []Content           `json:"input"`
	Questions map[string]Question `json:"questions"`
}

// Answer is the result for one question. Which fields are set depends on Type.
type Answer struct {
	Type string `json:"type"`

	// Yes/no: probability that the answer is yes (0.01 to 0.99).
	Noul *float64 `json:"noul,omitempty"`

	// Choice: the top option key.
	Choice string `json:"choice,omitempty"`

	// Score: probability-weighted average level index (can be fractional).
	Score *float64 `json:"score,omitempty"`
	// Score: level index ("0", "1", ...) -> description.
	Legend map[string]string `json:"legend,omitempty"`

	// Choice: option key -> probability. Score: level index -> probability.
	Probabilities map[string]float64 `json:"probabilities,omitempty"`

	// Estimated probability that the top answer is right.
	Confidence float64 `json:"confidence"`
}

// Prob returns P(yes) for a yes/no answer, or 0 if not set.
func (a Answer) Prob() float64 {
	if a.Noul == nil {
		return 0
	}
	return *a.Noul
}

// Yes reports whether a yes/no answer leans yes (P(yes) > 0.5).
func (a Answer) Yes() bool { return a.Prob() > 0.5 }

// Value returns the score for a score answer, or 0 if not set.
func (a Answer) Value() float64 {
	if a.Score == nil {
		return 0
	}
	return *a.Score
}

// ModalityTokens is one entry of Usage.InputTokensByModality.
type ModalityTokens struct {
	Modality string `json:"modality"`
	Tokens   int    `json:"tokens"`
}

// Usage reports token counts. Output tokens are always 0 for this model.
type Usage struct {
	TotalInputTokens      int              `json:"total_input_tokens"`
	InputTokensByModality []ModalityTokens `json:"input_tokens_by_modality"`
	TotalOutputTokens     int              `json:"total_output_tokens"`
	TotalTokens           int              `json:"total_tokens"`
}

// Response is the body returned by the Decisions API.
type Response struct {
	Answers map[string]Answer `json:"answers"`
	Usage   Usage             `json:"usage"`
}
