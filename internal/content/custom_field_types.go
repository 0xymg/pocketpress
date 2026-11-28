package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

var customColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var customIcon = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)

func editorOnlyField(kind string) bool {
	switch kind {
	case "tab", "accordion", "message":
		return true
	}
	return false
}

func normalizeFieldDefinitions(definitions []store.CustomField, depth int, fields fieldErrors) map[string]store.CustomField {
	if depth > 3 || len(definitions) == 0 || len(definitions) > 32 {
		fields.set("fields", "Add 1 to 32 fields. Groups can be nested up to three levels.")
		return nil
	}
	byKey := make(map[string]store.CustomField, len(definitions))
	for i := range definitions {
		f := &definitions[i]
		f.Label = strings.TrimSpace(f.Label)
		f.Instructions = strings.TrimSpace(f.Instructions)
		if !customFieldKey.MatchString(f.Key) || f.Label == "" || runeLen(f.Label) > 100 || runeLen(f.Instructions) > 2000 {
			fields.set("fields", "Use a label, up to 2,000 characters of instructions and a lowercase field key.")
		}
		if _, found := byKey[f.Key]; found {
			fields.set("fields", "Field keys must be unique within each group or layout.")
		}

		switch f.Type {
		case "text", "long_text", "url", "number", "boolean", "media", "email", "password", "range",
			"file", "gallery", "oembed", "wysiwyg", "color_picker", "date_picker", "date_time_picker",
			"time_picker", "google_map", "icon_picker", "link", "page_link", "post_object",
			"relationship", "taxonomy", "user", "tab", "accordion", "message":
		case "select", "checkbox", "radio", "button_group":
			if len(f.Options) == 0 || len(f.Options) > 40 {
				fields.set("fields", "Choice fields need between 1 and 40 options.")
			}
			seen := map[string]bool{}
			for j, option := range f.Options {
				option = strings.TrimSpace(option)
				if option == "" || runeLen(option) > 100 || seen[option] {
					fields.set("fields", "Choices must be unique and nonempty.")
				}
				f.Options[j], seen[option] = option, true
			}
		case "group", "repeater", "clone":
			normalizeFieldDefinitions(f.Fields, depth+1, fields)
		case "flexible_content":
			if len(f.Layouts) < 1 || len(f.Layouts) > 12 {
				fields.set("fields", "Flexible Content needs between 1 and 12 layouts.")
			}
			seen := map[string]bool{}
			for j := range f.Layouts {
				layout := &f.Layouts[j]
				layout.Label = strings.TrimSpace(layout.Label)
				if !customFieldKey.MatchString(layout.Key) || layout.Key == "acf_fc_layout" ||
					layout.Label == "" || runeLen(layout.Label) > 100 || seen[layout.Key] {
					fields.set("fields", "Use a label and a unique key for each layout.")
				}
				seen[layout.Key] = true
				children := normalizeFieldDefinitions(layout.Fields, depth+1, fields)
				if _, found := children["acf_fc_layout"]; found {
					fields.set("fields", "The key acf_fc_layout is reserved for the layout name.")
				}
			}
		default:
			fields.set("fields", "Choose a supported field type.")
		}
		switch f.Type {
		case "select", "checkbox", "radio", "button_group":
		default:
			f.Options = nil
		}
		switch f.Type {
		case "group", "repeater", "clone":
		default:
			f.Fields = nil
		}
		if f.Type != "flexible_content" {
			f.Layouts = nil
		}
		if f.Type == "range" {
			min, max, step := rangeBounds(*f)
			if min >= max || step <= 0 {
				fields.set("fields", "Range requires a minimum below its maximum and a positive step.")
			}
		} else {
			f.Min, f.Max, f.Step = nil, nil, nil
		}
		if editorOnlyField(f.Type) {
			f.Required, f.Default = false, nil
		}
		if f.Type == "password" {
			f.Default = nil
		}
		byKey[f.Key] = *f
	}
	return byKey
}

func rangeBounds(f store.CustomField) (float64, float64, float64) {
	min, max, step := 0.0, 100.0, 1.0
	if f.Min != nil {
		min = *f.Min
	}
	if f.Max != nil {
		max = *f.Max
	}
	if f.Step != nil {
		step = *f.Step
	}
	return min, max, step
}

func retainFieldDefinitions(old []store.CustomField, next map[string]store.CustomField, errors fieldErrors) {
	for _, previous := range old {
		field, exists := next[previous.Key]
		if !exists || field.Type != previous.Type {
			errors.set("fields", "Existing field keys and types are fixed.")
			continue
		}
		for _, option := range previous.Options {
			if !slices.Contains(field.Options, option) {
				errors.set("fields", "Existing choices must be retained.")
			}
		}
		retainFieldDefinitions(previous.Fields, fieldsByKey(field.Fields), errors)
		for _, layout := range previous.Layouts {
			i := slices.IndexFunc(field.Layouts, func(item store.CustomFieldLayout) bool { return item.Key == layout.Key })
			if i < 0 {
				errors.set("fields", "Existing layout keys are fixed.")
			} else {
				retainFieldDefinitions(layout.Fields, fieldsByKey(field.Layouts[i].Fields), errors)
			}
		}
	}
}

func fieldsByKey(definitions []store.CustomField) map[string]store.CustomField {
	result := make(map[string]store.CustomField, len(definitions))
	for _, field := range definitions {
		result[field.Key] = field
	}
	return result
}

func normalizeFieldDefaults(ctx context.Context, db store.DBTX, field *store.CustomField, errs fieldErrors) error {
	for i := range field.Fields {
		if err := normalizeFieldDefaults(ctx, db, &field.Fields[i], errs); err != nil {
			return err
		}
	}
	for i := range field.Layouts {
		for j := range field.Layouts[i].Fields {
			if err := normalizeFieldDefaults(ctx, db, &field.Layouts[i].Fields[j], errs); err != nil {
				return err
			}
		}
	}
	if len(field.Default) == 0 || bytes.Equal(field.Default, []byte("null")) {
		return nil
	}
	value, err := normalizeFieldValue(ctx, db, *field, field.Default, "custom_fields."+field.Key, false, errs)
	field.Default = value
	return err
}

func reconcileFieldValues(ctx context.Context, db store.DBTX, definitions []store.CustomField, values CustomFields, prefix string, required bool, errs fieldErrors) error {
	byKey := fieldsByKey(definitions)
	for key := range values {
		if _, ok := byKey[key]; !ok {
			errs.set(prefix+key, "Unknown custom field.")
		}
	}
	for _, field := range definitions {
		key := field.Key
		if editorOnlyField(field.Type) {
			delete(values, key)
			continue
		}
		raw := values[key]
		if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			raw = field.Default
		}
		if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			delete(values, key)
			if required && field.Required {
				errs.set(prefix+key, field.Label+" is required.")
			}
			continue
		}
		value, err := normalizeFieldValue(ctx, db, field, raw, prefix+key, required, errs)
		if err != nil {
			return err
		}
		values[key] = value
	}
	return nil
}

func normalizeFieldValue(ctx context.Context, db store.DBTX, f store.CustomField, raw json.RawMessage, path string, required bool, errs fieldErrors) (json.RawMessage, error) {
	invalid := func() (json.RawMessage, error) {
		errs.set(path, "Enter a valid value for "+f.Label+".")
		return raw, nil
	}
	switch f.Type {
	case "group", "clone", "repeater", "flexible_content":
		return normalizeStructuredField(ctx, db, f, raw, path, required, errs)
	case "boolean":
		var value bool
		if json.Unmarshal(raw, &value) != nil {
			return invalid()
		}
	case "number", "range":
		var value float64
		if json.Unmarshal(raw, &value) != nil {
			return invalid()
		}
		if f.Type == "range" {
			min, max, step := rangeBounds(f)
			offset := (value - min) / step
			if value < min || value > max || math.Abs(offset-math.Round(offset)) > 1e-7 {
				return invalid()
			}
		}
	case "checkbox", "gallery", "relationship", "taxonomy":
		var items []string
		if json.Unmarshal(raw, &items) != nil || len(items) > 50 {
			return invalid()
		}
		if required && f.Required && len(items) == 0 {
			errs.set(path, f.Label+" is required.")
		}
		seen := map[string]bool{}
		for _, item := range items {
			if item == "" || seen[item] {
				return invalid()
			}
			seen[item] = true
			if err := checkFieldReference(ctx, db, f, item); err != nil {
				if errors.Is(err, store.ErrNotFound) {
					return invalid()
				}
				return nil, err
			}
		}
	case "link":
		var link struct {
			URL    string `json:"url"`
			Title  string `json:"title"`
			NewTab bool   `json:"new_tab"`
		}
		if json.Unmarshal(raw, &link) != nil || !isHTTPURL(link.URL) || len(link.URL) > 2048 || runeLen(link.Title) > 200 {
			return invalid()
		}
		return json.Marshal(link)
	case "google_map":
		var point struct {
			Lat     *float64 `json:"lat"`
			Lng     *float64 `json:"lng"`
			Address string   `json:"address"`
		}
		if json.Unmarshal(raw, &point) != nil || point.Lat == nil || point.Lng == nil ||
			math.Abs(*point.Lat) > 90 || math.Abs(*point.Lng) > 180 || runeLen(point.Address) > 500 {
			return invalid()
		}
		return json.Marshal(point)
	case "wysiwyg":
		var document struct {
			JSON string `json:"json"`
			HTML string `json:"html"`
		}
		if json.Unmarshal(raw, &document) != nil || !hasEditorDocument(document.JSON, false) ||
			len(document.JSON) > 128<<10 || len(document.HTML) > 64<<10 {
			return invalid()
		}
		document.HTML = Sanitize(document.HTML)
		if required && f.Required && strings.TrimSpace(HTMLToText(document.HTML)) == "" {
			errs.set(path, f.Label+" is required.")
		}
		return json.Marshal(document)
	default:
		var value string
		if json.Unmarshal(raw, &value) != nil || strings.TrimSpace(value) == "" {
			return invalid()
		}
		valid := true
		switch f.Type {
		case "text", "password":
			valid = runeLen(value) <= 500
		case "long_text":
			valid = runeLen(value) <= 10000
		case "url", "file", "oembed":
			valid = len(value) <= 2048 && isHTTPURL(value)
		case "email":
			address, err := mail.ParseAddress(value)
			valid = err == nil && address.Address == value && len(value) <= 254
		case "color_picker":
			valid = customColor.MatchString(value)
		case "icon_picker":
			valid = customIcon.MatchString(value)
		case "date_picker", "date_time_picker", "time_picker":
			format := map[string]string{"date_picker": "2006-01-02", "date_time_picker": "2006-01-02T15:04", "time_picker": "15:04"}[f.Type]
			date, err := time.Parse(format, value)
			valid = err == nil && date.Format(format) == value
		default:
			if err := checkFieldReference(ctx, db, f, value); err != nil {
				if errors.Is(err, store.ErrNotFound) {
					return invalid()
				}
				return nil, err
			}
		}
		if !valid {
			return invalid()
		}
	}
	return raw, nil
}

func checkFieldReference(ctx context.Context, db store.DBTX, f store.CustomField, id string) error {
	switch f.Type {
	case "checkbox", "radio", "button_group", "select":
		if !slices.Contains(f.Options, id) {
			return store.ErrNotFound
		}
	case "media", "gallery":
		_, err := store.GetMediaByID(ctx, db, id)
		return err
	case "page_link", "post_object", "relationship":
		entry, err := store.GetPostByID(ctx, db, id)
		if err == nil && f.Type == "page_link" && entry.Kind != store.PostKindPage {
			return store.ErrNotFound
		}
		return err
	case "taxonomy":
		if term, ok := strings.CutPrefix(id, "category:"); ok {
			_, err := store.GetCategoryByID(ctx, db, term)
			return err
		}
		if term, ok := strings.CutPrefix(id, "tag:"); ok {
			_, err := store.GetTagByID(ctx, db, term)
			return err
		}
		return store.ErrNotFound
	case "user":
		_, err := store.GetUserByID(ctx, db, id)
		return err
	}
	return nil
}

func normalizeStructuredField(ctx context.Context, db store.DBTX, field store.CustomField, raw json.RawMessage, path string, required bool, errs fieldErrors) (json.RawMessage, error) {
	invalid := func(message string) (json.RawMessage, error) {
		errs.set(path, message)
		return raw, nil
	}
	if field.Type == "group" || field.Type == "clone" {
		var object CustomFields
		if json.Unmarshal(raw, &object) != nil || object == nil {
			return invalid("Enter values for " + field.Label + ".")
		}
		if err := reconcileFieldValues(ctx, db, field.Fields, object, path+".", required, errs); err != nil {
			return nil, err
		}
		return json.Marshal(object)
	}

	var rows []CustomFields
	if json.Unmarshal(raw, &rows) != nil || len(rows) > 50 {
		return invalid("Use up to 50 rows in " + field.Label + ".")
	}
	if required && field.Required && len(rows) == 0 {
		return invalid(field.Label + " needs at least one row.")
	}
	for _, row := range rows {
		if row == nil {
			return invalid("Enter valid rows for " + field.Label + ".")
		}
		definitions := field.Fields
		layout := row["acf_fc_layout"]
		if field.Type == "flexible_content" {
			var name string
			if json.Unmarshal(layout, &name) != nil {
				return invalid("Choose a layout for each row of " + field.Label + ".")
			}
			i := slices.IndexFunc(field.Layouts, func(item store.CustomFieldLayout) bool { return item.Key == name })
			if i < 0 {
				return invalid("Choose a supported layout for " + field.Label + ".")
			}
			definitions = field.Layouts[i].Fields
			delete(row, "acf_fc_layout")
		}
		if err := reconcileFieldValues(ctx, db, definitions, row, path+".", required, errs); err != nil {
			return nil, err
		}
		if field.Type == "flexible_content" {
			row["acf_fc_layout"] = layout
		}
	}
	return json.Marshal(rows)
}
