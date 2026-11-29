import { describe, expect, it } from 'vitest';
import { NAV_ITEMS } from '$lib/nav';
import { NAV_ICONS, NAV_ICON_SIZE, NAV_ICON_STROKE_WIDTH } from '$lib/nav-icons';

describe('NAV_ICONS', () => {
	it('maps every sidebar nav key to a Hugeicons glyph', () => {
		for (const { key } of NAV_ITEMS) {
			expect(NAV_ICONS[key].icon).not.toHaveLength(0);
			expect(NAV_ICONS[key].motion).not.toHaveLength(0);
			for (const { target } of NAV_ICONS[key].motion) {
				if (target !== 'icon') expect(NAV_ICONS[key].icon[target]).toBeDefined();
			}
		}
	});

	it('uses Animate UI Hugeicons stroke width and a compact sidebar size', () => {
		expect(NAV_ICON_STROKE_WIDTH).toBe(2);
		expect(NAV_ICON_SIZE).toBe(16);
	});
});
