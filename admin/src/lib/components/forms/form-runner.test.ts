import { describe, expect, it } from 'vitest';
import type { FormField } from '$lib/public-forms';
import { validateAnswers } from './form-runner';

function check(field: Partial<FormField> & Pick<FormField, 'type'>, answer: string | boolean) {
	const schema = { key: 'test', label: 'Test', required: false, ...field };
	return validateAnswers([schema], { test: answer });
}

describe('public answer validation', () => {
	it('uses inclusive numeric bounds, including zero, and rejects nonfinite values', () => {
		const field = { type: 'number' as const, min: 0, max: 5 };
		for (const value of ['0', '2.5', '5']) expect(check(field, value)).toEqual({ errors: {}, values: { test: Number(value) } });
		for (const value of ['-1', '6', 'Infinity', 'NaN']) expect(check(field, value).errors['values.test']).toBeTruthy();
	});
	it('counts length in Unicode code points and skips empty optional fields', () => {
		const field = { type: 'textarea' as const, min_length: 2, max_length: 2 };
		expect(check(field, ' 🗺🌍 ')).toEqual({ errors: {}, values: { test: '🗺🌍' } });
		expect(check(field, '  ')).toEqual({ errors: {}, values: {} });
		expect(Object.keys(check(field, '🗺').errors)).toEqual(['values.test']);
		expect(Object.keys(check(field, '🗺🌍🌏').errors)).toEqual(['values.test']);
	});
	it('accepts real Gregorian dates and rejects rollover, year zero and non-ISO values', () => {
		expect(check({ type: 'date' }, '2028-02-29').values.test).toBe('2028-02-29');
		for (const date of ['0000-01-01', '2026-02-29', '2028-13-01', '21/11/2026']) {
			expect(check({ type: 'date' }, date).errors['values.test']).toBeTruthy();
		}
	});
	it('restricts URL schemes and options while allowing international phone punctuation', () => {
		expect(check({ type: 'url' }, 'https://example.com/project').errors).toEqual({});
		for (const url of ['http:invalid', '/project', 'ftp://example.com']) expect(check({ type: 'url' }, url).errors['values.test']).toBeTruthy();
		expect(check({ type: 'radio', options: ['Yes'] }, 'No').errors['values.test']).toBeTruthy();
		expect(check({ type: 'tel' }, '+49 (0)89 1234').values.test).toBe('+49 (0)89 1234');
	});
});
