// Package forms manages editable form definitions, published snapshots and
// submissions. Each response preserves the fields and labels its visitor saw.
package forms

import (
	"encoding/json"
	"errors"
	"time"
)

type Step struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

type Field struct {
	Width       string   `json:"width,omitempty"`
	NewRow      bool     `json:"new_row,omitempty"`
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Required    bool     `json:"required"`
	Options     []string `json:"options,omitempty"`
	StepID      string   `json:"step_id,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	HelpText    string   `json:"help_text,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	MinLength   *int     `json:"min_length,omitempty"`
	MaxLength   *int     `json:"max_length,omitempty"`
}

type Definition struct {
	CaptchaProvider string  `json:"captcha_provider,omitempty"`
	Name            string  `json:"name"`
	Slug            string  `json:"slug"`
	Fields          []Field `json:"fields"`
	Steps           []Step  `json:"steps,omitempty"`
	SubmitLabel     string  `json:"submit_label"`
	SuccessMessage  string  `json:"success_message"`
}

// Input replaces the entire draft definition.
type Input = Definition

type Form struct {
	ID              string      `json:"id"`
	Draft           Definition  `json:"draft"`
	Published       *Definition `json:"published"`
	SlugLocked      bool        `json:"slug_locked"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	PublishedAt     *time.Time  `json:"published_at"`
	SubmissionCount int         `json:"submission_count"`
}

type Submission struct {
	ID        string                     `json:"id"`
	FormID    string                     `json:"form_id"`
	CreatedAt time.Time                  `json:"created_at"`
	Schema    Definition                 `json:"schema"`
	Values    map[string]json.RawMessage `json:"values"`
}

type SubmissionList struct {
	Submissions []Submission `json:"submissions"`
	TotalItems  int          `json:"total_items"`
	Page        int          `json:"page"`
	PerPage     int          `json:"per_page"`
}

type ValidationError struct{ Fields map[string]string }

func (e *ValidationError) Error() string { return "invalid form fields" }

var (
	ErrSlugTaken      = errors.New("form slug already in use")
	ErrHasSubmissions = errors.New("form has submissions")
	ErrCaptchaChanged = errors.New("form CAPTCHA provider changed")
	ErrCaptchaReplay  = errors.New("CAPTCHA token already redeemed")
)
