import type { FormDefinition, FormField, FormValues } from '$lib/public-forms';

export type Answers = Record<string, string | boolean>;

export function formSteps(definition: FormDefinition) {
	if (!definition.steps?.length) return [{ title: '', description: '', fields: definition.fields }];
	const ids = new Set(definition.steps.map(step => step.id));
	return definition.steps.map((step, index) => ({
		...step,
		fields: definition.fields.filter(field => field.step_id === step.id || (index === 0 && !ids.has(field.step_id ?? '')))
	}));
}

function textError(field: FormField, value: string): string {
	const length = Array.from(value).length;
	switch (field.type) {
		case 'text':
		case 'textarea': {
			const max = field.max_length ?? (field.type === 'text' ? 500 : 5000);
			if (field.min_length != null && length < field.min_length) return `Enter at least ${field.min_length} characters.`;
			if (length > max) return `Use up to ${max} characters.`;
			break;
		}
		case 'tel':
			if (length > 64) return 'Use up to 64 characters.';
			break;
		case 'email':
			if (length > 254 || !/^[^\s@]+@[^\s@]+$/.test(value)) return 'Enter a valid email address.';
			break;
		case 'radio':
		case 'select':
			if (!field.options?.includes(value)) return 'Choose an available option.';
			break;
		case 'date': {
			const date = new Date(value + 'T00:00:00Z');
			if (!/^\d{4}-\d{2}-\d{2}$/.test(value) || value.startsWith('0000') || !Number.isFinite(date.getTime()) ||
				date.toISOString().slice(0, 10) !== value) return 'Enter a valid date in YYYY-MM-DD format.';
			break;
		}
		case 'url':
			try {
				const parsed = new URL(value);
				if (length <= 2048 && /^https?:\/\//i.test(value) && parsed.hostname) break;
			} catch { /* Show the same field error for malformed and relative URLs. */ }
			return 'Enter an absolute HTTP or HTTPS URL.';
	}
	return '';
}

export function validateAnswers(fields: FormField[], answers: Answers, form?: HTMLFormElement) {
	const errors: Record<string, string> = {};
	const values: FormValues = {};
	for (const field of fields) {
		const key = 'values.' + field.key;
		const answer = Object.hasOwn(answers, field.key) ? answers[field.key] : '';
		if (field.type === 'checkbox') {
			values[field.key] = answer === true;
			if (field.required && answer !== true) errors[key] = 'Check this box to continue.';
			continue;
		}
		const value = String(answer).trim();
		const control = form?.elements.namedItem(key);
		if (control instanceof HTMLInputElement && control.validity.badInput) {
			errors[key] = field.type === 'date' ? 'Enter a valid date.' : 'Enter a valid number.';
		} else if (field.type === 'email' && control instanceof HTMLInputElement && control.validity.typeMismatch) {
			errors[key] = 'Enter a valid email address.';
		} else if (!value) {
			if (field.required) errors[key] = 'Complete this field.';
		} else if (field.type === 'number') {
			const n = Number(value);
			if (!Number.isFinite(n)) errors[key] = 'Enter a valid number.';
			else if (field.min != null && n < field.min) errors[key] = `Enter a number of at least ${field.min}.`;
			else if (field.max != null && n > field.max) errors[key] = `Enter a number of at most ${field.max}.`;
			else values[field.key] = n;
		} else {
			const error = textError(field, value);
			if (error) errors[key] = error;
			else values[field.key] = value;
		}
	}
	return { errors, values };
}
