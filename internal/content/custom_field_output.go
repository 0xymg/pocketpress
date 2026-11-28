package content

import (
	"context"
	"encoding/json"

	"github.com/pocketpress/pocketpress/internal/store"
)

func publicCustomFields(ctx context.Context, db store.DBTX, post store.Post) (map[string]any, error) {
	if post.CustomFields == "" || post.CustomFields == "{}" {
		return nil, nil
	}
	var values CustomFields
	if err := json.Unmarshal([]byte(post.CustomFields), &values); err != nil {
		return nil, err
	}
	groups, err := store.ListCustomFieldGroups(ctx, db, post.Kind)
	if err != nil {
		return nil, err
	}
	var definitions []store.CustomField
	for _, group := range groups {
		definitions = append(definitions, group.Fields...)
	}
	return projectFieldValues(ctx, db, definitions, values)
}

func projectFieldValues(ctx context.Context, db store.DBTX, definitions []store.CustomField, values CustomFields) (map[string]any, error) {
	result := make(map[string]any)
	for _, field := range definitions {
		raw, present := values[field.Key]
		if !present || field.Type == "password" || editorOnlyField(field.Type) {
			continue
		}
		value, err := projectFieldValue(ctx, db, field, raw)
		if err != nil {
			return nil, err
		}
		result[field.Key] = value
	}
	return result, nil
}

func projectFieldValue(ctx context.Context, db store.DBTX, field store.CustomField, raw json.RawMessage) (any, error) {
	switch field.Type {
	case "media":
		var id string
		if err := json.Unmarshal(raw, &id); err != nil {
			return nil, err
		}
		return lookupMedia(ctx, db, id)
	case "gallery":
		var ids []string
		if err := json.Unmarshal(raw, &ids); err != nil {
			return nil, err
		}
		images := make([]any, 0, len(ids))
		for _, id := range ids {
			image, err := lookupMedia(ctx, db, id)
			if err != nil {
				return nil, err
			}
			if image != nil {
				images = append(images, image)
			}
		}
		return images, nil
	case "wysiwyg":
		var document struct{ HTML string }
		if err := json.Unmarshal(raw, &document); err != nil {
			return nil, err
		}
		return document.HTML, nil
	case "group", "clone":
		var values CustomFields
		if err := json.Unmarshal(raw, &values); err != nil {
			return nil, err
		}
		return projectFieldValues(ctx, db, field.Fields, values)
	case "repeater", "flexible_content":
		var rows []CustomFields
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, err
		}
		result := make([]any, 0, len(rows))
		for _, row := range rows {
			definitions := field.Fields
			layout := row["acf_fc_layout"]
			if field.Type == "flexible_content" {
				var key string
				_ = json.Unmarshal(layout, &key)
				for _, item := range field.Layouts {
					if item.Key == key {
						definitions = item.Fields
						break
					}
				}
			}
			value, err := projectFieldValues(ctx, db, definitions, row)
			if err != nil {
				return nil, err
			}
			if len(layout) > 0 {
				value["acf_fc_layout"] = layout
			}
			result = append(result, value)
		}
		return result, nil
	}
	return raw, nil
}
