export interface FieldLayout {
	width?: 'full' | 'half' | 'third';
	new_row?: boolean;
}

const spans = { full: 12, half: 6, third: 4 } as const;

// Preserve reading and tab order when rows wrap or collapse on a narrow embed.
export function formRows<T>(items: readonly T[], fieldOf: (item: T) => FieldLayout): T[][] {
	const rows: T[][] = [];
	let used = 12;
	for (const item of items) {
		const field = fieldOf(item);
		const span = spans[field.width ?? 'full'];
		if (field.new_row || used + span > 12) {
			rows.push([]);
			used = 0;
		}
		rows[rows.length - 1].push(item);
		used += span;
	}
	return rows;
}

export function fieldColumnClass(width?: FieldLayout['width']): string {
	switch (width) {
		case 'half': return 'min-w-0 @md/form-grid:col-span-6';
		case 'third': return 'min-w-0 @md/form-grid:col-span-4';
		default: return 'min-w-0 @md/form-grid:col-span-12';
	}
}
