import { ApiError } from './api';
import type { FieldLayout } from './form-layout';

export type FormFieldType = 'text' | 'email' | 'textarea' | 'number' | 'select' | 'checkbox' | 'radio' | 'date' | 'url' | 'tel';
export type CaptchaProvider = 'turnstile' | 'hcaptcha';

export interface FormStep {
	id: string;
	title: string;
	description?: string;
}

export interface FormField extends FieldLayout {
	key: string;
	label: string;
	type: FormFieldType;
	required: boolean;
	options?: string[];
	step_id?: string;
	placeholder?: string;
	help_text?: string;
	min?: number;
	max?: number;
	min_length?: number;
	max_length?: number;
}

export interface FormDefinition {
	name: string;
	slug: string;
	fields: FormField[];
	steps?: FormStep[];
	captcha_provider?: CaptchaProvider;
	captcha_site_key?: string;
	submit_label: string;
	success_message: string;
}

export type FormValues = Record<string, string | number | boolean>;

async function request<T>(path: string, init: RequestInit): Promise<T> {
	const response = await fetch('/api/v1/forms/' + path, { ...init, credentials: 'omit', cache: 'no-store' });
	if (!response.ok) {
		const body = await response.json().catch(() => null);
		const error = body?.error;
		throw new ApiError(response.status, error?.code ?? 'unknown_error', error?.message ?? 'Form unavailable.', error?.details);
	}
	const body = await response.json();
	return body.data;
}

export function loadPublicForm(slug: string, signal?: AbortSignal): Promise<FormDefinition> {
	return request(encodeURIComponent(slug), { method: 'GET', signal });
}

export function submitPublicForm(slug: string, values: FormValues, website: string, captchaToken?: string): Promise<{ submitted: boolean }> {
	return request(encodeURIComponent(slug) + '/submissions', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ values, website, captcha_token: captchaToken })
	});
}
