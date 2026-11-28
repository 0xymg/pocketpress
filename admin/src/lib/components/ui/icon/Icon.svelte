<script lang="ts">
	import alignCenter from 'iconoir/icons/align-center.svg';
	import alignLeft from 'iconoir/icons/align-left.svg';
	import alignRight from 'iconoir/icons/align-right.svg';
	import copy from 'iconoir/icons/copy.svg';
	import crop from 'iconoir/icons/crop.svg';
	import database from 'iconoir/icons/regular/database.svg';
	import check from 'iconoir/icons/check.svg';
	import palette from 'iconoir/icons/palette.svg';
	import grid from 'iconoir/icons/view-grid.svg';
	import journal from 'iconoir/icons/journal-page.svg';
	import pages from 'iconoir/icons/multiple-pages.svg';
	import users from 'iconoir/icons/group.svg';
	import settings from 'iconoir/icons/settings.svg';
	import profile from 'iconoir/icons/profile-circle.svg';
	import form from 'iconoir/icons/task-list.svg';
	import folder from 'iconoir/icons/folder.svg';
	import key from 'iconoir/icons/key.svg';
	import layout from 'iconoir/icons/view-columns-2.svg';
	import trash from 'iconoir/icons/trash.svg';
	import archive from 'iconoir/icons/archive.svg';
	import bold from 'iconoir/icons/bold.svg';
	import code from 'iconoir/icons/code.svg';
	import italic from 'iconoir/icons/italic.svg';
	import link from 'iconoir/icons/link.svg';
	import list from 'iconoir/icons/list.svg';
	import logOut from 'iconoir/icons/log-out.svg';
	import mediaImage from 'iconoir/icons/media-image.svg';
	import menu from 'iconoir/icons/menu.svg';
	import minus from 'iconoir/icons/minus.svg';
	import moreHoriz from 'iconoir/icons/more-horiz.svg';
	import moonSat from 'iconoir/icons/moon-sat.svg';
	import navArrowDown from 'iconoir/icons/nav-arrow-down.svg';
	import navArrowRight from 'iconoir/icons/nav-arrow-right.svg';
	import numberedList from 'iconoir/icons/numbered-list-left.svg';
	import page from 'iconoir/icons/page.svg';
	import pageDown from 'iconoir/icons/page-down.svg';
	import plus from 'iconoir/icons/plus.svg';
	import quote from 'iconoir/icons/quote.svg';
	import redo from 'iconoir/icons/redo.svg';
	import shieldCheck from 'iconoir/icons/shield-check.svg';
	import strikethrough from 'iconoir/icons/strikethrough.svg';
	import sunLight from 'iconoir/icons/sun-light.svg';
	import text from 'iconoir/icons/text.svg';
	import underline from 'iconoir/icons/underline.svg';
	import undo from 'iconoir/icons/undo.svg';
	import { cn } from '$lib/utils.js';

	const icons = {
		alignCenter, alignLeft, alignRight, archive, bold, check, code, copy, crop, database, folder, form, grid, journal, pages, settings, users, italic, key, layout, link, list, logOut, palette, profile,
		mediaImage, menu, minus, moonSat, moreHoriz, navArrowDown, navArrowRight, numberedList, page, pageDown,
		plus, quote, redo, shieldCheck, strikethrough, sunLight, text, trash, underline, undo
	};

	let { name, class: className }: { name: keyof typeof icons; class?: string } = $props();
</script>

<span class={cn('icon inline-block size-4 shrink-0', className)} style:--icon={`url("${icons[name]}")`} aria-hidden="true"></span>

<style>
	.icon {
		background-color: currentColor;
		mask: var(--icon) center / contain no-repeat;
	}
</style>
