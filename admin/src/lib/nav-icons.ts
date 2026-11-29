import type { IconSvgElement } from '@hugeicons/svelte';
import {
	CalendarIcon,
	ClipboardCheckIcon,
	Copy01Icon,
	GalleryHorizontalIcon,
	LayoutDashboardIcon,
	PanelLeftIcon,
	PencilEdit02Icon,
	Settings02Icon,
	ShieldCheckIcon,
	UserIcon,
	UsersIcon
} from '@hugeicons/core-free-icons';
import type { NavItem } from '$lib/nav';

export interface IconMotion {
	target: number | 'icon';
	frames: Keyframe[];
	duration: number;
	delay?: number;
	drawStroke?: boolean;
}

interface NavIcon {
	icon: IconSvgElement;
	motion: IconMotion[];
}

export const NAV_ICON_SIZE = 16;
export const NAV_ICON_STROKE_WIDTH = 2;

// Ported from the default Hugeicons motions in the Animate UI registry:
// https://animate-ui.com/docs/icons/hugeicons
function transforms(
	target: IconMotion['target'],
	values: string[],
	duration: number,
	delay?: number
): IconMotion {
	return { target, frames: values.map((transform) => ({ transform })), duration, delay };
}

function vertical(target: number, offsets: number[], duration: number, delay?: number): IconMotion {
	return transforms(target, offsets.map((y) => `translateY(${y}px)`), duration, delay);
}

function drawCheck(target: number, duration: number, delay?: number): IconMotion {
	return { target, frames: [{ opacity: 0 }, { opacity: 1 }], duration, delay, drawStroke: true };
}

// Hugeicons stores both rings in one path. Give each ring its own animation target.
const [calendarRings, ...calendarBody] = CalendarIcon;
const [ringTag, ringAttrs] = calendarRings;
const calendar: IconSvgElement = [
	[ringTag, { ...ringAttrs, d: 'M8 2V6', key: 'ring-left' }],
	[ringTag, { ...ringAttrs, d: 'M16 2V6', key: 'ring-right' }],
	...calendarBody
];

export const NAV_ICONS: Record<NavItem['key'], NavIcon> = {
	dashboard: {
		icon: LayoutDashboardIcon,
		motion: [
			transforms(0, ['scaleY(1)', 'scaleY(.45)', 'scaleY(1)'], 600),
			transforms(1, ['scaleY(1)', 'scaleY(2.2)', 'scaleY(1)'], 600),
			transforms(2, ['scaleY(1)', 'scaleY(2.2)', 'scaleY(1)'], 600),
			transforms(3, ['scaleY(1)', 'scaleY(.45)', 'scaleY(1)'], 600)
		].map((motion) => ({
			...motion,
			frames: motion.frames.map((frame) => ({
				...frame,
				transformOrigin: motion.target === 0 || motion.target === 2 ? 'center top' : 'center bottom'
			}))
		}))
	},
	posts: {
		icon: PencilEdit02Icon,
		motion: [
			transforms(0, ['translate(0)', 'translate(-1px, 1px)', 'translate(.5px, -.5px)', 'translate(-1px, 1px)', 'translate(0)'], 800)
		]
	},
	pages: {
		icon: Copy01Icon,
		motion: [
			transforms(0, ['translate(0)', 'translate(1.5px, 1.5px)', 'translate(0)'], 600),
			transforms(1, ['translate(0)', 'translate(-1.5px, -1.5px)', 'translate(0)'], 600)
		]
	},
	calendar: {
		icon: calendar,
		motion: [vertical(0, [0, -1, 0, -.3, 0], 500), vertical(1, [0, -1, 0, -.3, 0], 500, 80)]
	},
	templates: {
		icon: PanelLeftIcon,
		motion: [transforms(1, ['translateX(0)', 'translateX(-2px)', 'translateX(0)'], 600)]
	},
	profile: {
		icon: UserIcon,
		motion: [vertical(0, [0, 2, -2, 0], 600), vertical(1, [0, 4, -2, 0], 600)]
	},
	reviews: {
		icon: ShieldCheckIcon,
		motion: [
			transforms('icon', ['scale(1)', 'scale(.92)', 'scale(1.04)', 'scale(1)'], 600),
			drawCheck(1, 400, 200)
		]
	},
	media: {
		icon: GalleryHorizontalIcon,
		motion: [0, 1].map((target) => ({
			target,
			frames: [
				{ opacity: 0, transform: `translateX(${target === 0 ? 4 : -4}px) scale(.8)` },
				{ opacity: 1, transform: 'translateX(0) scale(1)' }
			],
			duration: 450
		}))
	},
	forms: { icon: ClipboardCheckIcon, motion: [drawCheck(0, 600)] },
	users: {
		icon: UsersIcon,
		motion: [
			vertical(0, [0, 2, -2, 0], 600, 100),
			vertical(1, [0, 4, -2, 0], 600, 100),
			vertical(2, [0, 2, -2, 0], 600),
			vertical(3, [0, 4, -2, 0], 600)
		]
	},
	settings: {
		icon: Settings02Icon,
		motion: [transforms('icon', ['rotate(0deg)', 'rotate(90deg)', 'rotate(180deg)'], 1250)]
	}
};
