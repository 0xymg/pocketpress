package store

import (
	"context"
	"database/sql"
	"encoding/json"
)

type CustomField struct {
	Key          string              `json:"key"`
	Label        string              `json:"label"`
	Type         string              `json:"type"`
	Required     bool                `json:"required"`
	Options      []string            `json:"options,omitempty"`
	Default      json.RawMessage     `json:"default,omitempty"`
	Instructions string              `json:"instructions,omitempty"`
	Fields       []CustomField       `json:"fields,omitempty"`
	Layouts      []CustomFieldLayout `json:"layouts,omitempty"`
	Min          *float64            `json:"min,omitempty"`
	Max          *float64            `json:"max,omitempty"`
	Step         *float64            `json:"step,omitempty"`
}

type CustomFieldLayout struct {
	Key    string        `json:"key"`
	Label  string        `json:"label"`
	Fields []CustomField `json:"fields"`
}

type CustomFieldGroup struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	Kind   string        `json:"kind"`
	Fields []CustomField `json:"fields"`
}

const CustomFieldGroupKindBoth = "both"

func ListCustomFieldGroups(ctx context.Context, db DBTX, kind string) ([]CustomFieldGroup, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, name, kind, fields FROM custom_field_groups
		WHERE (? = '' OR kind IN (?, 'both')) ORDER BY name, id`, kind, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := make([]CustomFieldGroup, 0)
	for rows.Next() {
		var group CustomFieldGroup
		var definitions string
		if err := rows.Scan(&group.ID, &group.Name, &group.Kind, &definitions); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(definitions), &group.Fields); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

func SaveCustomFieldGroup(ctx context.Context, db DBTX, group CustomFieldGroup) (CustomFieldGroup, error) {
	definitions, err := json.Marshal(group.Fields)
	if err != nil {
		return CustomFieldGroup{}, err
	}
	if group.ID == "" {
		group.ID, err = NewID()
		if err != nil {
			return CustomFieldGroup{}, err
		}
		_, err = db.ExecContext(ctx, `INSERT INTO custom_field_groups (id, name, kind, fields) VALUES (?, ?, ?, ?)`,
			group.ID, group.Name, group.Kind, string(definitions))
		return group, err
	}
	var result sql.Result
	result, err = db.ExecContext(ctx, `UPDATE custom_field_groups SET name = ?, kind = ?, fields = ? WHERE id = ?`,
		group.Name, group.Kind, string(definitions), group.ID)
	if err != nil {
		return CustomFieldGroup{}, err
	}
	return group, requireRowsAffected(result)
}
