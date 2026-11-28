package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/pocketpress/pocketpress/internal/store"
)

type CustomFields map[string]json.RawMessage

var customFieldKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

func (s *Service) ListCustomFieldGroups(ctx context.Context, kind string) ([]store.CustomFieldGroup, error) {
	if kind != "" && kind != store.PostKindPost && kind != store.PostKindPage && kind != store.CustomFieldGroupKindBoth {
		return nil, &ValidationError{Fields: map[string]string{"kind": "Choose posts, pages or both."}}
	}
	return store.ListCustomFieldGroups(ctx, s.db, kind)
}

func (s *Service) SaveCustomFieldGroup(ctx context.Context, group store.CustomFieldGroup) (store.CustomFieldGroup, error) {
	fields := fieldErrors{}
	group.Name = strings.TrimSpace(group.Name)
	if group.Kind != store.PostKindPost && group.Kind != store.PostKindPage && group.Kind != store.CustomFieldGroupKindBoth {
		fields.set("kind", "Choose posts, pages or both.")
	}
	if group.Name == "" || runeLen(group.Name) > 100 {
		fields.set("name", "Enter a name of up to 100 characters.")
	}
	if len(group.Fields) == 0 || len(group.Fields) > 32 {
		fields.set("fields", "Add between 1 and 32 fields.")
	}
	byKey := normalizeFieldDefinitions(group.Fields, 0, fields)
	if err := fields.orNil(); err != nil {
		return store.CustomFieldGroup{}, err
	}

	var saved store.CustomFieldGroup
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		groups, err := store.ListCustomFieldGroups(ctx, tx, "")
		if err != nil {
			return err
		}
		var postCount, pageCount int
		for _, old := range groups {
			if old.ID == group.ID {
				if old.Kind != group.Kind && group.Kind != store.CustomFieldGroupKindBoth {
					fields.set("kind", "An existing group can only be expanded to posts and pages.")
				}
				retainFieldDefinitions(old.Fields, byKey, fields)
				continue
			}
			if group.Kind != store.CustomFieldGroupKindBoth && old.Kind != store.CustomFieldGroupKindBoth && old.Kind != group.Kind {
				continue
			}
			if old.Kind != store.PostKindPage {
				postCount += len(old.Fields)
			}
			if old.Kind != store.PostKindPost {
				pageCount += len(old.Fields)
			}
			for _, previous := range old.Fields {
				if _, exists := byKey[previous.Key]; exists {
					fields.set("fields", "Field key already exists: "+previous.Key)
				}
			}
		}
		if (group.Kind != store.PostKindPage && postCount+len(group.Fields) > 128) ||
			(group.Kind != store.PostKindPost && pageCount+len(group.Fields) > 128) {
			fields.set("fields", "A content type can have up to 128 custom fields.")
		}
		for i := range group.Fields {
			if err := normalizeFieldDefaults(ctx, tx, &group.Fields[i], fields); err != nil {
				return err
			}
		}
		if err := fields.orNil(); err != nil {
			return err
		}
		saved, err = store.SaveCustomFieldGroup(ctx, tx, group)
		return err
	})
	return saved, err
}

// reconcileCustomFields applies a key-based patch, validates stored values
// against their definitions and fills unset defaults.
func reconcileCustomFields(ctx context.Context, db store.DBTX, kind, current string, patch CustomFields, required bool) (string, error) {
	values := CustomFields{}
	if current != "" {
		if err := json.Unmarshal([]byte(current), &values); err != nil {
			return "", err
		}
	}
	groups, err := store.ListCustomFieldGroups(ctx, db, kind)
	if err != nil {
		return "", err
	}
	definitions := make([]store.CustomField, 0)
	for _, group := range groups {
		definitions = append(definitions, group.Fields...)
	}
	fields := fieldErrors{}
	byKey := fieldsByKey(definitions)
	for key := range values {
		if _, ok := byKey[key]; !ok {
			delete(values, key)
		}
	}
	for key, value := range patch {
		values[key] = value
	}
	if err := reconcileFieldValues(ctx, db, definitions, values, "custom_fields.", required, fields); err != nil {
		return "", err
	}
	if err := fields.orNil(); err != nil {
		return "", err
	}
	data, err := json.Marshal(values)
	return string(data), err
}

func contentJSONOrLegacyFields(raw string) string {
	if raw == "" {
		return "{}"
	}
	return raw
}

var ErrDraftOnly = errors.New("operation requires a draft")
