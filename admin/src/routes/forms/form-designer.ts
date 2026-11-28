import type { FormField, FormFieldType, FormStep } from '$lib/public-forms';

import textIcon from 'iconoir/icons/input-field.svg';
import alignLeftIcon from 'iconoir/icons/align-left.svg';
import profileIcon from 'iconoir/icons/mail.svg';
import numberedListIcon from 'iconoir/icons/numbered-list-left.svg';
import navArrowDownIcon from 'iconoir/icons/nav-arrow-down.svg';
import checkIcon from 'iconoir/icons/check-square.svg';
import listIcon from 'iconoir/icons/list-select.svg';
import gridIcon from 'iconoir/icons/calendar.svg';
import linkIcon from 'iconoir/icons/link.svg';
import phoneIcon from 'iconoir/icons/phone.svg';

export const fieldTypes = [
	{ value: 'text', label: 'Short text', icon: textIcon },
	{ value: 'textarea', label: 'Long text', icon: alignLeftIcon },
	{ value: 'email', label: 'Email', icon: profileIcon },
	{ value: 'number', label: 'Number', icon: numberedListIcon },
	{ value: 'select', label: 'Dropdown', icon: navArrowDownIcon },
	{ value: 'checkbox', label: 'Checkbox', icon: checkIcon },
	{ value: 'radio', label: 'Multiple choice', icon: listIcon },
	{ value: 'date', label: 'Date', icon: gridIcon },
	{ value: 'url', label: 'Website', icon: linkIcon },
	{ value: 'tel', label: 'Phone', icon: phoneIcon }
] as const satisfies readonly { value: FormFieldType; label: string; icon: string }[];

export interface FieldRow {
	uid: number;
	field: FormField;
	options: string;
	customKey: boolean;
}
let nextUid = 0;
export function fieldRow(field: FormField): FieldRow {
	return { uid: ++nextUid, field: { ...field }, options: field.options?.join('\n') ?? '', customKey: !!field.key };
}

export function fieldValue(row: FieldRow): FormField {
	const { options, min, max, min_length, max_length, ...field } = row.field;
	return {
		...field,
		...(field.type === 'select' || field.type === 'radio' ? { options: row.options.split('\n').map(value => value.trim()).filter(Boolean) } : {}),
		...(field.type === 'number' ? { min, max } : {}),
		...(field.type === 'text' || field.type === 'textarea' ? { min_length, max_length } : {})
	};
}

export function groupedRows(rows: FieldRow[], steps?: FormStep[]) {
	return steps?.length ? steps.flatMap(step => rows.filter(row => row.field.step_id === step.id)) : rows;
}

export function placeRow(rows: FieldRow[], row: FieldRow, stepId: string, before: number | null, steps?: FormStep[]) {
	if (before === row.uid) return rows;
	const others = rows.filter(item => item.uid !== row.uid);
	row.field.step_id = stepId || undefined;
	const index = before === null ? -1 : others.findIndex(item => item.uid === before);
	others.splice(index < 0 ? others.length : index, 0, row);
	return groupedRows(others, steps);
}

export function copyKey(key: string, rows: FieldRow[]) {
	const keys = new Set(rows.map(row => row.field.key));
	const stem = key || 'field';
	for (let number = 1; ; number++) {
		const suffix = number === 1 ? '_copy' : '_copy_' + number;
		const value = stem.slice(0, 64 - suffix.length) + suffix;
		if (!keys.has(value)) return value;
	}
}
