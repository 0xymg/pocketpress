package forms

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketpress/pocketpress/internal/content"
)

const maxSteps = 12
const maxFields = 32
const maxOptions = 40
const maxValuesSize = 128 << 10

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

func normalizeDefinition(in Input, fallbackSlug string, publishing bool) (Definition, error) {
	fields := map[string]string{}
	d := in
	switch d.CaptchaProvider {
	case "", "turnstile", "hcaptcha":
	default:
		fields["captcha_provider"] = "Choose a supported CAPTCHA provider."
	}
	d.Name = strings.TrimSpace(d.Name)
	if n := utf8.RuneCountInString(d.Name); n < 1 || n > 120 {
		fields["name"] = "Enter a name of up to 120 characters."
	}
	slug := strings.TrimSpace(d.Slug)
	if slug == "" {
		slug = fallbackSlug
	}
	if slug == "" {
		slug = d.Name
	}
	d.Slug = content.Slugify(slug)
	if len(d.Slug) == 0 || len(d.Slug) > 100 {
		fields["slug"] = "Enter a URL slug of up to 100 characters."
	}
	d.SubmitLabel = strings.TrimSpace(d.SubmitLabel)
	if d.SubmitLabel == "" {
		d.SubmitLabel = "Submit"
	}
	if utf8.RuneCountInString(d.SubmitLabel) > 80 {
		fields["submit_label"] = "Use up to 80 characters."
	}
	d.SuccessMessage = strings.TrimSpace(d.SuccessMessage)
	if d.SuccessMessage == "" {
		d.SuccessMessage = "Thank you for your submission."
	}
	if utf8.RuneCountInString(d.SuccessMessage) > 500 {
		fields["success_message"] = "Use up to 500 characters."
	}

	if len(in.Fields) > maxFields || (publishing && len(in.Fields) == 0) {
		fields["fields"] = "Add between 1 and 32 fields before publishing."
		return Definition{}, &ValidationError{Fields: fields}
	}
	if len(in.Steps) > maxSteps {
		fields["steps"] = "Use up to 12 steps."
		return Definition{}, &ValidationError{Fields: fields}
	}
	d.Steps = slices.Clone(in.Steps)
	stepFields := make(map[string]int, len(d.Steps))
	for i := range d.Steps {
		step := &d.Steps[i]
		path := fmt.Sprintf("steps.%d.", i)
		step.ID = strings.TrimSpace(step.ID)
		step.Title = strings.TrimSpace(step.Title)
		step.Description = strings.TrimSpace(step.Description)
		if _, seen := stepFields[step.ID]; seen || !keyPattern.MatchString(step.ID) {
			fields[path+"id"] = "Give each step a unique lowercase identifier of up to 64 characters."
		}
		stepFields[step.ID] = 0
		if (publishing && step.Title == "") || utf8.RuneCountInString(step.Title) > 120 {
			fields[path+"title"] = "Enter a step title of up to 120 characters."
		}
		if utf8.RuneCountInString(step.Description) > 500 {
			fields[path+"description"] = "Use up to 500 characters."
		}
	}
	d.Fields = make([]Field, 0, len(in.Fields))
	seen := make(map[string]bool, len(in.Fields))
	for i, f := range in.Fields {
		path := fmt.Sprintf("fields.%d.", i)
		f.Key = strings.TrimSpace(f.Key)
		f.Label = strings.TrimSpace(f.Label)
		if (publishing && f.Key == "") || (f.Key != "" && (!keyPattern.MatchString(f.Key) || seen[f.Key])) {
			fields[path+"key"] = "Use a unique key starting with a lowercase letter, followed by lowercase letters, digits or underscores."
		}
		seen[f.Key] = true
		if (publishing && f.Label == "") || utf8.RuneCountInString(f.Label) > 120 {
			fields[path+"label"] = "Enter a label of up to 120 characters."
		}
		switch f.Width {
		case "", "full", "half", "third":
		default:
			fields[path+"width"] = "Choose full, half or third width."
		}
		f.StepID = strings.TrimSpace(f.StepID)
		if len(d.Steps) > 0 || f.StepID != "" {
			if _, exists := stepFields[f.StepID]; !exists || f.StepID == "" {
				fields[path+"step_id"] = "Choose an existing step for this field."
			} else {
				stepFields[f.StepID]++
			}
		}
		f.Placeholder = strings.TrimSpace(f.Placeholder)
		f.HelpText = strings.TrimSpace(f.HelpText)
		if utf8.RuneCountInString(f.Placeholder) > 200 {
			fields[path+"placeholder"] = "Use up to 200 characters."
		}
		if utf8.RuneCountInString(f.HelpText) > 500 {
			fields[path+"help_text"] = "Use up to 500 characters."
		}
		validateFieldLimits(f, path, fields)
		switch f.Type {
		case "text", "textarea", "email", "number", "checkbox", "url", "date", "tel":
			f.Options = nil
		case "select", "radio":
			if len(f.Options) > maxOptions || (publishing && len(f.Options) == 0) {
				fields[path+"options"] = "Choose between 1 and 40 options."
				break
			}
			choices := make(map[string]bool, len(f.Options))
			options := make([]string, 0, len(f.Options))
			for _, item := range f.Options {
				option := strings.TrimSpace(item)
				if option == "" && !publishing {
					continue
				}
				if option == "" || utf8.RuneCountInString(option) > 120 || choices[option] {
					fields[path+"options"] = "Use unique options of up to 120 characters."
					break
				}
				choices[option] = true
				options = append(options, option)
			}
			f.Options = options
		default:
			fields[path+"type"] = "Choose a supported field type."
		}
		d.Fields = append(d.Fields, f)
	}
	if publishing {
		for i, step := range d.Steps {
			if stepFields[step.ID] == 0 {
				fields[fmt.Sprintf("steps.%d.fields", i)] = "Add at least one field to this step."
			}
		}
	}
	if len(fields) > 0 {
		return Definition{}, &ValidationError{Fields: fields}
	}
	return d, nil
}

func textLimit(kind string) int {
	if kind == "textarea" {
		return 5000
	}
	return 500
}

// Pointer limits distinguish an unset bound from an explicitly configured zero.
func validateFieldLimits(f Field, path string, fields map[string]string) {
	if f.Min != nil && (f.Type != "number" || math.IsNaN(*f.Min) || math.IsInf(*f.Min, 0)) {
		fields[path+"min"] = "Minimum must be a finite bound on a number field."
	}
	if f.Max != nil && (f.Type != "number" || math.IsNaN(*f.Max) || math.IsInf(*f.Max, 0)) {
		fields[path+"max"] = "Maximum must be a finite bound on a number field."
	}
	if f.Min != nil && f.Max != nil && *f.Max < *f.Min {
		fields[path+"max"] = "Maximum must be at least the minimum."
	}

	textField := f.Type == "text" || f.Type == "textarea"
	limit := textLimit(f.Type)
	if f.MinLength != nil && (!textField || *f.MinLength < 0 || *f.MinLength > limit) {
		fields[path+"min_length"] = fmt.Sprintf("Choose a text length from 0 to %d.", limit)
	}
	if f.MaxLength != nil && (!textField || *f.MaxLength < 0 || *f.MaxLength > limit) {
		fields[path+"max_length"] = fmt.Sprintf("Choose a text length from 0 to %d.", limit)
	}
	if f.MinLength != nil && f.MaxLength != nil && *f.MaxLength < *f.MinLength {
		fields[path+"max_length"] = "Maximum length must be at least the minimum length."
	}
}

func normalizeValues(d Definition, values map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	fields := map[string]string{}
	normalized := map[string]json.RawMessage{}
	known := make(map[string]bool, len(d.Fields))
	for _, f := range d.Fields {
		known[f.Key] = true
	}
	if len(values) > maxFields {
		return nil, &ValidationError{Fields: map[string]string{"values": "Too many submitted fields."}}
	}
	total := 0
	for key, raw := range values {
		total += len(key) + len(raw)
		if total > maxValuesSize {
			return nil, &ValidationError{Fields: map[string]string{"values": "Submission is too large."}}
		}
		if !known[key] {
			if !keyPattern.MatchString(key) {
				fields["values"] = "Unrecognized field."
				continue
			}
			fields["values."+key] = "Unrecognized field."
		}
	}
	for _, f := range d.Fields {
		key := "values." + f.Key
		raw := bytes.TrimSpace(values[f.Key])
		if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			if f.Required {
				fields[key] = f.Label + " is required."
			}
			continue
		}
		switch f.Type {
		case "checkbox":
			var answer bool
			if json.Unmarshal(raw, &answer) != nil || f.Required && !answer {
				fields[key] = "Choose a valid response for " + f.Label + "."
				continue
			}
			normalized[f.Key] = raw
		case "number":
			var number float64
			if json.Unmarshal(raw, &number) != nil {
				fields[key] = "Enter a number."
				continue
			}
			if f.Min != nil && number < *f.Min {
				fields[key] = fmt.Sprintf("Enter a number of at least %g.", *f.Min)
				continue
			}
			if f.Max != nil && number > *f.Max {
				fields[key] = fmt.Sprintf("Enter a number of at most %g.", *f.Max)
				continue
			}
			normalized[f.Key] = raw
		default:
			var answer string
			if json.Unmarshal(raw, &answer) != nil {
				fields[key] = "Enter text."
				continue
			}
			answer = strings.TrimSpace(answer)
			if answer == "" {
				if f.Required {
					fields[key] = f.Label + " is required."
				}
				continue
			}
			if message := validateText(f, answer); message != "" {
				fields[key] = message
				continue
			}
			normalized[f.Key], _ = json.Marshal(answer)
		}
	}
	if len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}
	return normalized, nil
}

func validateText(f Field, v string) string {
	n := utf8.RuneCountInString(v)
	switch f.Type {
	case "text", "textarea":
		if f.MinLength != nil && n < *f.MinLength {
			return fmt.Sprintf("Enter at least %d characters.", *f.MinLength)
		}
		limit := textLimit(f.Type)
		if f.MaxLength != nil {
			limit = *f.MaxLength
		}
		if n > limit {
			return fmt.Sprintf("Use up to %d characters.", limit)
		}
	case "date":
		date, err := time.Parse(time.DateOnly, v)
		if err != nil || date.Year() < 1 {
			return "Enter a valid date in YYYY-MM-DD format."
		}
	case "url":
		u, err := url.Parse(v)
		if n > 2048 || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
			return "Enter an absolute HTTP or HTTPS URL."
		}
	case "tel":
		if n > 64 {
			return "Use up to 64 characters."
		}
	case "email":
		addr, err := mail.ParseAddress(v)
		if n > 254 || err != nil || addr.Address != v {
			return "Enter a valid email address."
		}
	case "select", "radio":
		for _, option := range f.Options {
			if option == v {
				return ""
			}
		}
		return "Choose an available option."
	}
	return ""
}
