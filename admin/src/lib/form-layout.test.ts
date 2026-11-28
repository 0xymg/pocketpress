import { describe, expect, it } from 'vitest';
import { formRows, type FieldLayout } from './form-layout';

describe('responsive form rows', () => {
	const group = (fields: FieldLayout[]) => formRows(fields, f => f).map(row => row.length);
	it('keeps legacy fields in individual rows', () => {
		expect(group([])).toEqual([]);
		expect(group([{}, {}])).toEqual([1, 1]);
	});
	it('packs half and third widths in order and honors explicit row breaks', () => {
		expect(group([{ width: 'half' }, { width: 'half' }, ...Array(3).fill({ width: 'third' })])).toEqual([2, 3]);
		expect(group([{ width: 'half' }, { width: 'third', new_row: true }, { width: 'third' }, { width: 'half' }])).toEqual([1, 2, 1]);
	});
});
