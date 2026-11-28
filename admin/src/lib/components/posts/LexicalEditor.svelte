<script lang="ts" module>
	/** Image supplied to the editor — by URL prompt today, by the media browser later. */
	export interface InsertedImage {
		src: string;
		alt?: string;
	}

	/**
	 * Hook the "insert image" action calls. Defaults to a URL prompt; the media
	 * picker passes its own implementation. Returning null cancels the insert.
	 */
	export type InsertImageHook = () => Promise<InsertedImage | null>;

	export interface LexicalEditorProps {
		/** Serialized Lexical editor state JSON to load. '', '{}' and invalid → empty. */
		initialJson?: string;
		/** Fired once, right after mount, with the editor's canonical serialization. */
		onReady?: (json: string, html: string) => void;
		/** Debounced (~300ms) on every content change: (contentJson, contentHtml). */
		onChange?: (json: string, html: string) => void;
		/** Media hook — see InsertImageHook. Omitted → URL prompt. */
		onInsertImage?: InsertImageHook;
		/** Marks the field invalid (mirrors aria-invalid on the shadcn inputs). */
		invalid?: boolean;
		/** Accessible name for the content region. */
		ariaLabel?: string;
		compactField?: boolean;
	}
</script>

<script lang="ts">
	/**
	 * The optional formatting toolbar sits above the writing surface. With
	 * it closed, text selections show the floating formatting controls.
	 * The gutter button and slash commands share the block menu.
	 */
	import { onMount, onDestroy, tick } from 'svelte';
	import {
		createEditor,
		$getRoot as getRoot,
		$getSelection as getSelection,
		$getNearestNodeFromDOMNode as getNearestNodeFromDOMNode,
		$createNodeSelection as createNodeSelection,
		$isParagraphNode as isParagraphNode,
		$addUpdateTag as addUpdateTag,
		$isRangeSelection as isRangeSelection,
		$setSelection as setSelection,
		$createParagraphNode as createParagraphNode,
		$insertNodes as insertNodes,
		$getNodeByKey as getNodeByKey,
		FORMAT_TEXT_COMMAND,
		UNDO_COMMAND,
		REDO_COMMAND,
		CAN_UNDO_COMMAND,
		CAN_REDO_COMMAND,
		CLEAR_HISTORY_COMMAND,
		PASTE_COMMAND,
		KEY_ARROW_DOWN_COMMAND,
		KEY_ARROW_UP_COMMAND,
		KEY_ENTER_COMMAND,
		KEY_ESCAPE_COMMAND,
		COMMAND_PRIORITY_LOW,
		COMMAND_PRIORITY_HIGH,
		HISTORY_PUSH_TAG,
		SKIP_DOM_SELECTION_TAG,
		type LexicalEditor,
		type LexicalNode,
		type RangeSelection,
		type TextFormatType
	} from 'lexical';
	import {
		registerRichText,
		$createHeadingNode as createHeadingNode,
		$createQuoteNode as createQuoteNode,
		$isHeadingNode as isHeadingNode,
		$isQuoteNode as isQuoteNode,
		type HeadingTagType
	} from '@lexical/rich-text';
	import {
		registerList,
		ListNode,
		INSERT_UNORDERED_LIST_COMMAND,
		INSERT_ORDERED_LIST_COMMAND,
		REMOVE_LIST_COMMAND,
		$isListNode as isListNode
	} from '@lexical/list';
	import {
		TOGGLE_LINK_COMMAND,
		$toggleLink as toggleLinkNodes,
		$isLinkNode as isLinkNode
	} from '@lexical/link';
	import {
		$createCodeNode as createCodeNode,
		$isCodeNode as isCodeNode
	} from '@lexical/code';
	import { $generateHtmlFromNodes as generateHtmlFromNodes } from '@lexical/html';
	import { registerHistory, createEmptyHistoryState } from '@lexical/history';
	import { $setBlocksType as setBlocksType } from '@lexical/selection';
	import {
		mergeRegister,
		$getNearestNodeOfType as getNearestNodeOfType,
		$insertNodeToNearestRoot as insertNodeToNearestRoot
	} from '@lexical/utils';
	import {
		registerMarkdownShortcuts,
		HEADING,
		QUOTE,
		UNORDERED_LIST,
		ORDERED_LIST,
		CODE,
		LINK,
		TEXT_FORMAT_TRANSFORMERS
	} from '@lexical/markdown';
	import { cn } from '$lib/utils.js';
	import { Button } from '$lib/components/ui/button/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import Select from '$lib/components/ui/select/select.svelte';
	import ImageCropDialog from './ImageCropDialog.svelte';
	import InsertFormPicker from './InsertFormPicker.svelte';
	import { FormNode, type EmbeddedForm } from './lexical/form-node';
	import { POST_NODES } from './lexical/post-nodes';
	import { $createImageNode as createImageNode, $isImageNode as isImageNode, type ImageAlignment } from './lexical/image-node';
	import {
		$createHorizontalRuleNode as createHorizontalRuleNode
	} from './lexical/hr-node';
	import {
		floatingToolbarPosition,
		addButtonTop,
		filterBlockMenu,
		isEditorEmpty,
		type BlockAction,
		type BlockMenuGroup
	} from './editor-model';

	// Markdown shortcuts matching our block/format set (no checklist/image
	// markdown — those blocks are inserted via the "+"/slash menu instead).
	const MARKDOWN_TRANSFORMERS = [
		HEADING,
		QUOTE,
		UNORDERED_LIST,
		ORDERED_LIST,
		CODE,
		LINK,
		...TEXT_FORMAT_TRANSFORMERS
	];

	let {
		initialJson = '',
		onReady,
		onChange,
		onInsertImage,
		invalid = false,
		ariaLabel = 'Content',
		compactField = false
	}: LexicalEditorProps = $props();

	let rootEl: HTMLDivElement;
	let containerEl: HTMLDivElement;
	let floatingEl = $state<HTMLDivElement | null>(null);
	let editor: LexicalEditor;
	let mounted = $state(false);
	const LOAD_FIELD = 'load-custom-field';
	let unregister: () => void = () => {};
	let changeTimer: ReturnType<typeof setTimeout> | undefined;
	let uiRaf = 0;

	const toolbarPreference = 'pp:post-editor:toolbar';
	const toolbarId = $props.id();
	let toolbarOpen = $state(false);
	let canUndo = $state(false);
	let canRedo = $state(false);
	let lastSelection: RangeSelection | null = null;

	// --- Inline format + block state (read from the live selection) ----------
	type BlockType = Exclude<BlockAction, 'image' | 'hr' | 'form'>;
	const blockTypes: { value: BlockType; label: string }[] = [
		{ value: 'paragraph', label: 'Paragraph' },
		{ value: 'h1', label: 'Heading 1' },
		{ value: 'h2', label: 'Heading 2' },
		{ value: 'h3', label: 'Heading 3' },
		{ value: 'bullet', label: 'Unordered list' },
		{ value: 'number', label: 'Ordered list' },
		{ value: 'quote', label: 'Blockquote' },
		{ value: 'code', label: 'Code block' }
	];
	let blockType = $state<BlockType>('paragraph');
	let isBold = $state(false);
	let isItalic = $state(false);
	let isUnderline = $state(false);
	let isStrikethrough = $state(false);
	let isCode = $state(false);
	let isSubscript = $state(false);
	let isSuperscript = $state(false);
	let isLink = $state(false);
	let contentEmpty = $state(true);
	let editorFocused = $state(false);
	let selectedImage = $state<{ key: string; alt: string; width?: number; alignment: ImageAlignment } | null>(null);
	let imageWidthInput = $state<HTMLInputElement>();
	let imageToolbarTop = $state(0);
	let cancelImageResize: (() => void) | null = null;
	let cropTarget = $state<{ key: string; src: string; alt: string } | null>(null);
	const minImageWidth = 24;
	const maxImageWidth = 4096;
	const imageAlignments = [
		{ value: 'left', label: 'Align left', icon: 'alignLeft' },
		{ value: 'center', label: 'Align center', icon: 'alignCenter' },
		{ value: 'right', label: 'Align right', icon: 'alignRight' }
	] as const;

	// Non-reactive selection facts captured in the read, consumed by syncUi().
	let hasTextSelection = false;
	let activeBlockKey: string | null = null;
	let slashParaKey: string | null = null;
	let slashQuery = '';
	let formPickerOpen = $state(false);
	let formInsertion: { selection: RangeSelection | null; slashKey: string | null } | null = null;
	let linkNodeKey: string | null = null;
	let linkNodeUrl = '';

	let linkPopover = $state<{ visible: boolean; url: string; left: number; top: number }>({
		visible: false,
		url: '',
		left: 0,
		top: 0
	});

	function isHttpUrl(s: string): boolean {
		return /^https?:\/\/\S+$/i.test(s);
	}

	// --- Floating toolbar / "+" / block menu (reactive UI) -------------------
	let floating = $state<{ visible: boolean; left: number; top: number; below: boolean }>({
		visible: false,
		left: 0,
		top: 0,
		below: false
	});
	let addBtn = $state<{ visible: boolean; top: number }>({ visible: false, top: 0 });
	let blockMenu = $state<{
		open: boolean;
		mode: 'add' | 'slash';
		left: number;
		top: number;
		groups: BlockMenuGroup[];
		active: number;
	}>({ open: false, mode: 'add', left: 0, top: 0, groups: [], active: 0 });

	const flatMenu = $derived(blockMenu.groups.flatMap((g) => g.items));

	const theme = {
		paragraph: 'pp-p',
		heading: { h1: 'pp-h1', h2: 'pp-h2', h3: 'pp-h3', h4: 'pp-h4', h5: 'pp-h5', h6: 'pp-h6' },
		quote: 'pp-quote',
		list: { ul: 'pp-ul', ol: 'pp-ol', listitem: 'pp-li' },
		link: 'pp-link',
		code: 'pp-code-block',
		text: {
			bold: 'pp-bold',
			italic: 'pp-italic',
			underline: 'pp-underline',
			strikethrough: 'pp-strikethrough',
			code: 'pp-inline-code',
			subscript: 'pp-sub',
			superscript: 'pp-sup'
		}
	};

	function serialize(): [string, string] {
		const state = editor.getEditorState();
		const json = JSON.stringify(state.toJSON());
		let html = '';
		state.read(() => {
			html = generateHtmlFromNodes(editor, null);
		});
		return [json, html];
	}

	export function flushChanges(): void {
		if (changeTimer === undefined) return;
		clearTimeout(changeTimer);
		changeTimer = undefined;
		onChange?.(...serialize());
	}

	function scheduleChange() {
		clearTimeout(changeTimer);
		if (compactField) {
			changeTimer = undefined;
			onChange?.(...serialize());
		} else {
			changeTimer = setTimeout(flushChanges, 300);
		}
	}

	function refreshToolbar() {
		const selection = getSelection();
		const root = getRoot();
		const first = root.getFirstChild();
		contentEmpty = isEditorEmpty(root.getTextContent(), root.getChildrenSize()) &&
			(!first || (isParagraphNode(first) && first.getChildrenSize() === 0));

		hasTextSelection = false;
		activeBlockKey = null;
		slashParaKey = null;
		slashQuery = '';
		linkNodeKey = null;

		if (selectedImage) {
			const key = selectedImage.key;
			const node = getNodeByKey(key);
			if (isImageNode(node)) {
				selectedImage = { key, alt: node.getAltText(), ...node.getLayout() };
				activeBlockKey = key;
				return;
			}
			clearImageSelection();
		}

		if (!isRangeSelection(selection)) return;

		lastSelection = selection.clone();
		isBold = selection.hasFormat('bold');
		isItalic = selection.hasFormat('italic');
		isUnderline = selection.hasFormat('underline');
		isStrikethrough = selection.hasFormat('strikethrough');
		isCode = selection.hasFormat('code');
		isSubscript = selection.hasFormat('subscript');
		isSuperscript = selection.hasFormat('superscript');

		const anchorNode = selection.anchor.getNode();
		const topLevel =
			anchorNode.getKey() === 'root' ? anchorNode : anchorNode.getTopLevelElementOrThrow();
		activeBlockKey = topLevel.getKey();

		if (isListNode(topLevel)) {
			const nearestList = getNearestNodeOfType(anchorNode, ListNode) ?? topLevel;
			blockType = nearestList.getListType() === 'number' ? 'number' : 'bullet';
		} else if (isHeadingNode(topLevel)) {
			const tag = topLevel.getTag();
			blockType = tag === 'h1' || tag === 'h2' || tag === 'h3' ? tag : 'paragraph';
		} else if (isCodeNode(topLevel)) {
			blockType = 'code';
		} else if (isQuoteNode(topLevel)) {
			blockType = 'quote';
		} else {
			blockType = 'paragraph';
		}

		const parent = anchorNode.getParent();
		const linkNode: LexicalNode | null = isLinkNode(parent)
			? parent
			: isLinkNode(anchorNode)
				? anchorNode
				: null;
		isLink = !!linkNode;
		// Link popover shows for a collapsed caret resting inside a link.
		if (linkNode && selection.isCollapsed() && isLinkNode(linkNode)) {
			linkNodeKey = linkNode.getKey();
			linkNodeUrl = linkNode.getURL();
		} else {
			linkNodeKey = null;
			linkNodeUrl = '';
		}

		hasTextSelection = !selection.isCollapsed() && selection.getTextContent().trim().length > 0;

		// Slash-menu trigger: a collapsed caret in a top-level paragraph or
		// heading whose text starts with "/" (no space yet). Query is whatever
		// follows. A space cancels it, matching Payload.
		const topType = topLevel.getType();
		if (selection.isCollapsed() && (topType === 'paragraph' || topType === 'heading')) {
			const text = topLevel.getTextContent();
			if (text.startsWith('/') && !text.includes(' ')) {
				slashParaKey = topLevel.getKey();
				slashQuery = text.slice(1);
			}
		}
	}

	function scheduleUiSync() {
		cancelAnimationFrame(uiRaf);
		uiRaf = requestAnimationFrame(syncUi);
	}

	function syncUi() {
		if (!containerEl || !editor) return;
		const container = containerEl.getBoundingClientRect();
		if (selectedImage) {
			const image = editor.getElementByKey(selectedImage.key)?.getBoundingClientRect();
			if (image) {
				const metrics = getComputedStyle(document.documentElement);
				const header = parseFloat(metrics.fontSize) *
					(parseFloat(metrics.getPropertyValue('--app-header-height')) || 0);
				const top = Math.max(image.top + 6, header + 6);
				imageToolbarTop = Math.max(4, Math.min(top, Math.max(image.top + 6, image.bottom - 36)) - container.top);
			}
		}

		// Floating selection toolbar.
		let floatingVisible = false;
		if (!toolbarOpen && hasTextSelection) {
			const domSel = window.getSelection();
			if (domSel && domSel.rangeCount > 0 && !domSel.isCollapsed) {
				const rect = domSel.getRangeAt(0).getBoundingClientRect();
				if (rect.width > 0 || rect.height > 0) {
					const size = floatingEl
						? { width: floatingEl.offsetWidth || 320, height: floatingEl.offsetHeight || 40 }
						: { width: 320, height: 40 };
					const pos = floatingToolbarPosition(rect, container, size);
					floating = { visible: true, ...pos };
					floatingVisible = true;
				}
			}
		}
		if (!floatingVisible && floating.visible) floating = { ...floating, visible: false };

		// Link popover (collapsed caret inside a link; mutually exclusive with
		// the selection toolbar).
		if (linkNodeKey && !floatingVisible) {
			const el = editor.getElementByKey(linkNodeKey);
			if (el) {
				const r = el.getBoundingClientRect();
				linkPopover = {
					visible: true,
					url: linkNodeUrl,
					left: Math.max(6, r.left - container.left),
					top: r.bottom - container.top + 6
				};
			} else {
				linkPopover = { ...linkPopover, visible: false };
			}
		} else if (linkPopover.visible) {
			linkPopover = { ...linkPopover, visible: false };
		}

		// Slash menu.
		if (slashParaKey && !formPickerOpen) {
			const el = editor.getElementByKey(slashParaKey);
			if (el) {
				const br = el.getBoundingClientRect();
				openBlockMenu('slash', br.left - container.left + 8, br.bottom - container.top + 4, slashQuery);
			}
		} else if (blockMenu.open && blockMenu.mode === 'slash') {
			closeBlockMenu();
		}

		// "+" add-block gutter button (aligned to the active block).
		if (editorFocused && activeBlockKey && !floatingVisible) {
			const el = editor.getElementByKey(activeBlockKey);
			addBtn = el
				? { visible: true, top: addButtonTop(el.getBoundingClientRect(), container) }
				: { visible: false, top: 0 };
		} else if (!(blockMenu.open && blockMenu.mode === 'add')) {
			addBtn = { visible: false, top: 0 };
		}
	}

	function loadInitial(source = initialJson) {
		const json = source.trim();
		const tag = compactField ? LOAD_FIELD : undefined;
		let applied = false;
		if (json && json !== '{}') {
			try {
				const state = editor.parseEditorState(json);
				if (!state.isEmpty()) {
					editor.setEditorState(state, { tag });
					applied = true;
				}
			} catch {
				applied = false;
			}
		}
		if (!applied) {
			editor.update(
				() => {
					const root = getRoot();
					if (compactField) root.clear();
					if (root.getChildrenSize() === 0) root.append(createParagraphNode());
				},
				{ discrete: true, tag }
			);
		}
		clearTimeout(changeTimer);
		changeTimer = undefined;
		const [j, h] = serialize();
		onReady?.(j, h);
	}

	onMount(() => {
		try {
			toolbarOpen = localStorage.getItem(toolbarPreference) === 'shown';
		} catch {
			// The toolbar is still usable without browser storage.
		}

		editor = createEditor({
			namespace: 'pocketpress',
			theme,
			nodes: POST_NODES,
			onError: (error) => console.error('[LexicalEditor]', error)
		});
		editor.setRootElement(rootEl);

		unregister = mergeRegister(
			registerRichText(editor),
			registerHistory(editor, createEmptyHistoryState(), 1000),
			registerList(editor),
			registerMarkdownShortcuts(editor, MARKDOWN_TRANSFORMERS),
			editor.registerCommand(CAN_UNDO_COMMAND, (value) => {
				canUndo = value;
				return false;
			}, COMMAND_PRIORITY_LOW),
			editor.registerCommand(CAN_REDO_COMMAND, (value) => {
				canRedo = value;
				return false;
			}, COMMAND_PRIORITY_LOW),
			editor.registerCommand(
				TOGGLE_LINK_COMMAND,
				(payload) => {
					if (payload === null) {
						toggleLinkNodes(null);
					} else if (typeof payload === 'string') {
						toggleLinkNodes(payload);
					} else {
						const { url, ...rest } = payload;
						toggleLinkNodes(url, rest);
					}
					return true;
				},
				COMMAND_PRIORITY_LOW
			),
			// Paste a raw URL over selected text → wrap it in a link (Payload's
			// auto-link-on-paste). Any other paste falls through to the default.
			editor.registerCommand(
				PASTE_COMMAND,
				(event) => {
					const selection = getSelection();
					if (!isRangeSelection(selection) || selection.isCollapsed()) return false;
					const clip = (event as ClipboardEvent).clipboardData?.getData('text/plain') ?? '';
					const url = clip.trim();
					if (!isHttpUrl(url)) return false;
					event.preventDefault();
					editor.dispatchCommand(TOGGLE_LINK_COMMAND, url);
					return true;
				},
				COMMAND_PRIORITY_HIGH
			),
			// Block-menu keyboard nav intercepts Enter/Arrows/Escape as high-priority
			// Lexical commands (not a DOM handler) so the default rich-text Enter
			// can't also insert a newline while the menu is open.
			editor.registerCommand(
				KEY_ARROW_DOWN_COMMAND,
				(event) => {
					if (!blockMenu.open) return false;
					event?.preventDefault();
					moveMenu(1);
					return true;
				},
				COMMAND_PRIORITY_HIGH
			),
			editor.registerCommand(
				KEY_ARROW_UP_COMMAND,
				(event) => {
					if (!blockMenu.open) return false;
					event?.preventDefault();
					moveMenu(-1);
					return true;
				},
				COMMAND_PRIORITY_HIGH
			),
			editor.registerCommand(
				KEY_ENTER_COMMAND,
				(event) => {
					if (!blockMenu.open) return false;
					const items = blockMenu.groups.flatMap((g) => g.items);
					if (!items.length) return false;
					event?.preventDefault();
					chooseBlock(items[blockMenu.active].action);
					return true;
				},
				COMMAND_PRIORITY_HIGH
			),
			editor.registerCommand(
				KEY_ESCAPE_COMMAND,
				() => {
					if (!blockMenu.open) return false;
					closeBlockMenu();
					return true;
				},
				COMMAND_PRIORITY_HIGH
			),
			editor.registerUpdateListener(({ editorState, dirtyElements, dirtyLeaves, tags }) => {
				editorState.read(() => refreshToolbar());
				scheduleUiSync();
				if (tags.has(LOAD_FIELD) || (dirtyElements.size === 0 && dirtyLeaves.size === 0)) return;
				scheduleChange();
			}),
			editor.registerRootListener((next, prev) => {
				if (prev) {
					prev.removeEventListener('focus', onEditorFocus);
					prev.removeEventListener('blur', onEditorBlur);
					prev.removeEventListener('click', selectImage);
					prev.removeEventListener('keydown', selectImage, true);
					prev.removeEventListener('pointerdown', startImageResize);
				}
				if (next) {
					next.addEventListener('focus', onEditorFocus);
					next.addEventListener('blur', onEditorBlur);
					next.addEventListener('click', selectImage);
					next.addEventListener('keydown', selectImage, true);
					next.addEventListener('pointerdown', startImageResize);
				}
			})
		);

		loadInitial();
		mounted = true;
		window.addEventListener('scroll', scheduleUiSync, true);
		window.addEventListener('resize', scheduleUiSync);
	});

	$effect(() => {
		const source = initialJson.trim();
		if (!mounted || !compactField) return;
		const state = editor.getEditorState();
		const current = state.read(() => getRoot().getTextContent());
		if (source ? JSON.stringify(state.toJSON()) !== source : current !== '' || state.read(() => getRoot().getChildrenSize() > 1)) {
			loadInitial(source);
			editor.dispatchCommand(CLEAR_HISTORY_COMMAND, undefined);
		}
	});

	onDestroy(() => {
		cancelImageResize?.();
		clearTimeout(changeTimer);
		cancelAnimationFrame(uiRaf);
		unregister();
		editor?.setRootElement(null);
		window.removeEventListener('scroll', scheduleUiSync, true);
		window.removeEventListener('resize', scheduleUiSync);
	});

	function onEditorFocus() {
		editorFocused = true;
		scheduleUiSync();
	}
	function onEditorBlur() {
		// Delay so a click on the floating toolbar / block menu isn't treated as
		// leaving the editor.
		setTimeout(() => {
			const active = document.activeElement;
			if (containerEl && active && containerEl.contains(active)) return;
			editorFocused = false;
			floating = { ...floating, visible: false };
			addBtn = { visible: false, top: 0 };
			blockHandle = { ...blockHandle, open: false };
		}, 120);
	}

	function clearImageSelection() {
		if (!selectedImage) return;
		cancelImageResize?.();
		editor.getElementByKey(selectedImage.key)?.removeAttribute('data-selected');
		selectedImage = null;
	}

	function selectImage(event: MouseEvent | KeyboardEvent) {
		const keyboard = event instanceof KeyboardEvent;
		if (keyboard && event.key !== 'Enter' && event.key !== ' ') return;
		if (!(event.target instanceof Element) || event.target.closest('[data-resize-corner]')) return;
		const image = event.target.closest('[data-pp-image]');
		if (!image) {
			if (!keyboard) clearImageSelection();
			return;
		}
		event.preventDefault();
		if (keyboard) event.stopPropagation();
		editor.update(() => {
			const node = getNearestNodeFromDOMNode(image);
			if (!isImageNode(node)) return;
			clearImageSelection();
			const key = node.getKey();
			selectedImage = { key, alt: node.getAltText(), ...node.getLayout() };
			image.setAttribute('data-selected', '');
			closeBlockMenu();
			const selection = createNodeSelection();
			selection.add(key);
			addUpdateTag(SKIP_DOM_SELECTION_TAG);
			setSelection(selection);
		}, { discrete: true });
		syncUi();
		if (keyboard) void tick().then(() => imageWidthInput?.focus());
	}

	function updateImage(change: { alignment: ImageAlignment } | { width: number | undefined } | { alt: string }) {
		const key = selectedImage?.key;
		if (!key) return;
		editor.update(() => {
			const image = getNodeByKey(key);
			if (!isImageNode(image)) return;
			if ('width' in change) image.setWidth(change.width);
			else if ('alt' in change) image.setAltText(change.alt);
			else image.setAlignment(change.alignment);
		}, { discrete: true, tag: [HISTORY_PUSH_TAG, SKIP_DOM_SELECTION_TAG] });
	}

	function startImageResize(event: PointerEvent) {
		if (event.button !== 0 || !event.isPrimary || !selectedImage || cancelImageResize) return;
		const handle = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-resize-corner]') : null;
		if (!handle) return;
		const { key } = selectedImage;
		const block = editor.getElementByKey(key);
		const image = block?.querySelector('img');
		if (!block?.contains(handle) || !image) return;
		const bounds = image.getBoundingClientRect();
		const maximumWidth = Math.min(maxImageWidth, Math.floor(block.getBoundingClientRect().width));
		if (bounds.width <= 0 || bounds.height <= 0 || maximumWidth < minImageWidth) return;

		event.preventDefault();
		const corner = handle.dataset.resizeCorner ?? '';
		const horizontal = corner.endsWith('left') ? -1 : 1;
		const vertical = corner.startsWith('top') ? -1 : 1;
		const initialWidth = Math.round(bounds.width);
		const originalStyle = image.style.width;
		const ratio = bounds.width / bounds.height;
		const pointerId = event.pointerId;
		const listeners = new AbortController();
		const options = { signal: listeners.signal };

		function widthAt(move: PointerEvent) {
			const dx = (move.clientX - event.clientX) * horizontal;
			const dy = (move.clientY - event.clientY) * vertical * ratio;
			const delta = Math.abs(dx) >= Math.abs(dy) ? dx : dy;
			if (Math.abs(delta) < 1) return initialWidth;
			return Math.max(minImageWidth, Math.min(maximumWidth, Math.round(bounds.width + delta)));
		}

		const finish = () => {
			listeners.abort();
			image.style.width = originalStyle;
			cancelImageResize = null;
			if (handle.hasPointerCapture?.(pointerId)) handle.releasePointerCapture(pointerId);
		};

		cancelImageResize = finish;
		window.addEventListener('pointermove', (move) => {
			if (move.pointerId === pointerId) image.style.width = `${widthAt(move)}px`;
		}, options);
		window.addEventListener('pointerup', (up) => {
			if (up.pointerId !== pointerId) return;
			const width = widthAt(up);
			finish();
			if (width !== initialWidth && selectedImage?.key === key) updateImage({ width });
		}, options);
		window.addEventListener('pointercancel', (cancel) => {
			if (cancel.pointerId === pointerId) finish();
		}, options);
		handle.addEventListener('lostpointercapture', finish, options);
		window.addEventListener('keydown', (key) => {
			if (key.key === 'Escape') finish();
		}, options);
		window.addEventListener('blur', finish, options);
		handle.setPointerCapture?.(pointerId);
	}

	function openCrop() {
		if (!selectedImage) return;
		const { key } = selectedImage;
		const image = editor.getElementByKey(key)?.querySelector('img');
		const src = image?.getAttribute('src');
		if (image && src) cropTarget = { key, src, alt: image.alt };
	}

	function applyCrop(src: string) {
		const target = cropTarget;
		cropTarget = null;
		if (!target) return;
		editor.update(() => {
			const node = getNodeByKey(target.key);
			if (isImageNode(node) && node.getSource() === target.src) node.replaceSource(src);
		}, { discrete: true, tag: [HISTORY_PUSH_TAG, SKIP_DOM_SELECTION_TAG] });
	}

	function setImageWidth(input: HTMLInputElement) {
		if (input.validity.badInput) {
			input.value = selectedImage?.width?.toString() ?? '';
			return;
		}
		const width = input.value === '' ? undefined : Math.max(minImageWidth, Math.min(maxImageWidth, Math.round(input.valueAsNumber)));
		input.value = width?.toString() ?? '';
		if (width !== selectedImage?.width) updateImage({ width });
	}

	// --- Actions -------------------------------------------------------------
	function toggleToolbar() {
		toolbarOpen = !toolbarOpen;
		try {
			localStorage.setItem(toolbarPreference, toolbarOpen ? 'shown' : 'hidden');
		} catch {
			// The current editor still reflects the preference.
		}
		scheduleUiSync();
	}

	function withFormattingSelection(action: () => void) {
		editor.update(() => {
			if (!isRangeSelection(getSelection())) {
				if (lastSelection && getNodeByKey(lastSelection.anchor.key) && getNodeByKey(lastSelection.focus.key)) {
					setSelection(lastSelection.clone());
				} else {
					getRoot().selectEnd();
				}
			}
			action();
		});
	}

	function format(type: TextFormatType) {
		withFormattingSelection(() => editor.dispatchCommand(FORMAT_TEXT_COMMAND, type));
	}

	function applyBlock(action: BlockAction) {
		if (action === 'image') {
			insertImage();
			return;
		}
		if (action === 'hr') {
			editor.update(() => insertNodeToNearestRoot(createHorizontalRuleNode()));
			return;
		}
		if (action === 'bullet') {
			editor.dispatchCommand(INSERT_UNORDERED_LIST_COMMAND, undefined);
			return;
		}
		if (action === 'number') {
			editor.dispatchCommand(INSERT_ORDERED_LIST_COMMAND, undefined);
			return;
		}
		if (blockType === 'bullet' || blockType === 'number') {
			editor.dispatchCommand(REMOVE_LIST_COMMAND, undefined);
		}
		editor.update(() => {
			const selection = getSelection();
			if (!isRangeSelection(selection)) return;
			if (action === 'h1' || action === 'h2' || action === 'h3') {
				setBlocksType(selection, () => createHeadingNode(action as HeadingTagType));
			} else if (action === 'quote') {
				setBlocksType(selection, () => createQuoteNode());
			} else if (action === 'code') {
				setBlocksType(selection, () => createCodeNode());
			} else {
				setBlocksType(selection, () => createParagraphNode());
			}
		});
	}

	function selectBlockType(value: string) {
		const type = blockTypes.find((item) => item.value === value);
		if (type) withFormattingSelection(() => applyBlock(type.value));
	}

	function toggleBlockType(type: 'bullet' | 'number' | 'quote') {
		selectBlockType(blockType === type ? 'paragraph' : type);
	}

	// --- Block drag/move handle -------------------------------------------------
	// A faithful pointer-drag reorder in vanilla Lexical is fragile (drop-target
	// hit-testing across decorator/list nodes), so the six-dot handle opens a
	// Move up / Move down / Delete menu instead — solid and keyboard-reachable.
	let blockHandle = $state<{ open: boolean; top: number }>({ open: false, top: 0 });

	function toggleHandleMenu() {
		blockHandle = { open: !blockHandle.open, top: addBtn.top };
	}

	function moveBlock(dir: 'up' | 'down') {
		const key = activeBlockKey;
		blockHandle = { ...blockHandle, open: false };
		if (!key) return;
		editor.update(() => {
			const node = getNodeByKey(key);
			if (!node) return;
			if (dir === 'up') {
				const prev = node.getPreviousSibling();
				if (prev) prev.insertBefore(node);
			} else {
				const next = node.getNextSibling();
				if (next) next.insertAfter(node);
			}
		});
		editor.focus();
	}

	function deleteBlock() {
		const key = activeBlockKey;
		blockHandle = { ...blockHandle, open: false };
		if (!key) return;
		editor.update(() => getNodeByKey(key)?.remove());
		editor.focus();
	}

	function editLink() {
		const url = window.prompt('Link URL (leave blank to remove)', isLink ? '' : 'https://');
		if (url === null) return;
		withFormattingSelection(() => editor.dispatchCommand(TOGGLE_LINK_COMMAND, url.trim() || null));
	}

	async function defaultInsertImage(): Promise<InsertedImage | null> {
		const src = window.prompt('Image URL');
		if (!src || !src.trim()) return null;
		const alt = window.prompt('Alt text (optional)') ?? '';
		return { src: src.trim(), alt };
	}

	async function insertImage() {
		const provider = onInsertImage ?? defaultInsertImage;
		const result = await provider();
		if (!result || !result.src) return;
		editor.update(() => {
			insertNodes([createImageNode({ src: result.src, alt: result.alt ?? '' })]);
		});
	}

	// --- Block menu (shared by "+" and "/") ----------------------------------
	function openBlockMenu(mode: 'add' | 'slash', left: number, top: number, query = '') {
		const groups = filterBlockMenu(query);
		const count = groups.flatMap((g) => g.items).length;
		const keepActive = blockMenu.open && blockMenu.mode === mode;
		blockMenu = {
			open: true,
			mode,
			left,
			top,
			groups,
			active: keepActive ? Math.min(blockMenu.active, Math.max(0, count - 1)) : 0
		};
	}

	function closeBlockMenu() {
		if (blockMenu.open) blockMenu = { ...blockMenu, open: false };
	}

	function toggleAddMenu() {
		if (blockMenu.open && blockMenu.mode === 'add') {
			closeBlockMenu();
			return;
		}
		openBlockMenu('add', 32, addBtn.top + 30, '');
	}

	function openFormPicker(slashKey: string | null = null) {
		formInsertion = { selection: lastSelection?.clone() ?? null, slashKey };
		closeBlockMenu();
		formPickerOpen = true;
	}

	function closeFormPicker() {
		formPickerOpen = false;
		formInsertion = null;
		void tick().then(() => editor?.focus());
	}

	function insertForm(form: EmbeddedForm) {
		const target = formInsertion;
		closeFormPicker();
		editor.update(() => {
			addUpdateTag(HISTORY_PUSH_TAG);
			const node = new FormNode(form);
			const slashBlock = target?.slashKey ? getNodeByKey(target.slashKey) : null;
			if (slashBlock && /^\/\S*$/.test(slashBlock.getTextContent())) {
				slashBlock.replace(node);
			} else {
				const selection = target?.selection;
				if (selection && getNodeByKey(selection.anchor.key) && getNodeByKey(selection.focus.key)) {
					setSelection(selection.clone());
				} else {
					getRoot().selectEnd();
				}
				insertNodeToNearestRoot(node);
			}
			const next = node.getNextSibling();
			if (isParagraphNode(next)) next.selectStart();
			else node.insertAfter(createParagraphNode()).selectStart();
		});
	}

	function chooseBlock(action: BlockAction) {
		const mode = blockMenu.mode;
		const paraKey = slashParaKey;
		if (action === 'form') {
			openFormPicker(mode === 'slash' ? paraKey : null);
			return;
		}
		closeBlockMenu();
		if (mode === 'slash' && paraKey) {
			// Strip the "/query" text from the slash paragraph before applying.
			editor.update(() => {
				const node = getNodeByKey(paraKey) as { clear?: () => void; selectEnd?: () => void } | null;
				if (node && typeof node.clear === 'function') {
					node.clear();
					node.selectEnd?.();
				}
			});
		}
		applyBlock(action);
		editor.focus();
	}

	function moveMenu(delta: number) {
		const len = blockMenu.groups.flatMap((g) => g.items).length;
		if (!len) return;
		blockMenu = { ...blockMenu, active: (blockMenu.active + delta + len) % len };
	}
</script>

<svelte:window
	onfocusin={(event) => {
		if (selectedImage && !cropTarget && event.target instanceof Node && !containerEl?.contains(event.target)) clearImageSelection();
	}}
	onkeydown={(event) => {
		if (event.key !== 'Escape' || !selectedImage || !(event.target instanceof Node) || !containerEl?.contains(event.target)) return;
		const image = editor.getElementByKey(selectedImage.key);
		clearImageSelection();
		image?.focus();
	}}
/>

{#snippet formatButtons()}
	<div class="flex items-center gap-0.5">
		<button type="button" class="pp-fmt" aria-label="Bold" title="Bold" aria-pressed={isBold} onclick={() => format('bold')}>
			<Icon name="bold" />
		</button>
		<button type="button" class="pp-fmt" aria-label="Italic" title="Italic" aria-pressed={isItalic} onclick={() => format('italic')}>
			<Icon name="italic" />
		</button>
		<button type="button" class="pp-fmt" aria-label="Underline" title="Underline" aria-pressed={isUnderline} onclick={() => format('underline')}>
			<Icon name="underline" />
		</button>
		<button type="button" class="pp-fmt" aria-label="Strikethrough" title="Strikethrough" aria-pressed={isStrikethrough} onclick={() => format('strikethrough')}>
			<Icon name="strikethrough" />
		</button>
		<button type="button" class="pp-fmt" aria-label="Subscript" title="Subscript" aria-pressed={isSubscript} onclick={() => format('subscript')}>
			<span class="text-[12px]">X<sub class="text-[9px]">2</sub></span>
		</button>
		<button type="button" class="pp-fmt" aria-label="Superscript" title="Superscript" aria-pressed={isSuperscript} onclick={() => format('superscript')}>
			<span class="text-[12px]">X<sup class="text-[9px]">2</sup></span>
		</button>
		<button type="button" class="pp-fmt" aria-label="Inline code" title="Inline code" aria-pressed={isCode} onclick={() => format('code')}>
			<Icon name="code" />
		</button>
		<button type="button" class="pp-fmt" aria-label="Link" title="Link" aria-pressed={isLink} onclick={editLink}>
			<Icon name="link" />
		</button>
	</div>
{/snippet}

<div class="flex flex-wrap items-center gap-1.5 border-b border-stone-100 bg-stone-50/60 px-2.5 py-1 compact:py-0.5">
	<Button variant="ghost" size="sm" class="gap-1.5 text-xs text-stone-700" onmousedown={(event) => event.preventDefault()} onclick={insertImage}>
		<Icon name="mediaImage" />
		Add Media
	</Button>
	<Button variant="ghost" size="sm" class="gap-1.5 text-xs text-stone-700" onmousedown={(event) => event.preventDefault()} onclick={() => openFormPicker()}>
		<Icon name="form" /> Add form
	</Button>
	<Button
		variant="ghost"
		size="sm"
		class="ml-auto gap-1.5 text-xs text-stone-600"
		aria-expanded={toolbarOpen}
		aria-controls={toolbarOpen ? toolbarId : undefined}
		onmousedown={(event) => event.preventDefault()}
		onclick={toggleToolbar}
	>
		<Icon name="text" />
		{toolbarOpen ? 'Hide toolbar' : 'Show toolbar'}
		<Icon name="navArrowDown" class={cn('size-3 transition-transform', toolbarOpen && 'rotate-180')} />
	</Button>
</div>
{#if toolbarOpen}
	<div
		id={toolbarId}
		role="toolbar"
		aria-label="Formatting"
		tabindex="-1"
		class="flex flex-wrap items-center gap-x-2 gap-y-1 border-b border-stone-100 bg-card px-3 py-1.5 compact:py-1"
		onmousedown={(event) => event.preventDefault()}
	>
		<div class="flex items-center gap-0.5 border-r border-stone-100 pr-2">
			<button type="button" class="pp-fmt" aria-label="Undo" title="Undo" disabled={!canUndo} onclick={() => editor.dispatchCommand(UNDO_COMMAND, undefined)}>
				<Icon name="undo" />
			</button>
			<button type="button" class="pp-fmt" aria-label="Redo" title="Redo" disabled={!canRedo} onclick={() => editor.dispatchCommand(REDO_COMMAND, undefined)}>
				<Icon name="redo" />
			</button>
		</div>
		<Select label="Block type" value={blockType} items={blockTypes} onValueChange={selectBlockType} triggerClass="h-7 min-w-28" />
		{@render formatButtons()}
		<div class="flex items-center gap-0.5 border-l border-stone-100 pl-2">
			<button type="button" class="pp-fmt" aria-label="Bulleted list" title="Bulleted list" aria-pressed={blockType === 'bullet'} onclick={() => toggleBlockType('bullet')}>
				<Icon name="list" />
			</button>
			<button type="button" class="pp-fmt" aria-label="Numbered list" title="Numbered list" aria-pressed={blockType === 'number'} onclick={() => toggleBlockType('number')}>
				<Icon name="numberedList" />
			</button>
			<button type="button" class="pp-fmt" aria-label="Blockquote" title="Blockquote" aria-pressed={blockType === 'quote'} onclick={() => toggleBlockType('quote')}>
				<Icon name="quote" />
			</button>
			<button type="button" class="pp-fmt" aria-label="Insert divider" title="Insert divider" onclick={() => withFormattingSelection(() => applyBlock('hr'))}>
				<Icon name="minus" />
			</button>
		</div>
	</div>
{/if}
<div bind:this={containerEl} class={cn('pp-rt relative rounded-b-lg bg-card', invalid && 'ring-1 ring-inset ring-destructive')}>
	<div class="relative">
		{#if addBtn.visible || blockMenu.open || blockHandle.open}
			<!-- Six-dot block handle: move up / down / delete -->
			<button
				type="button"
				aria-label="Block actions"
				aria-expanded={blockHandle.open}
				class="absolute left-0 z-[3] flex h-6 w-5 items-center justify-center rounded-[3px] text-stone-300 transition-colors hover:bg-stone-100 hover:text-stone-600"
				style={`top:${addBtn.top + 2}px`}
				onmousedown={(e) => e.preventDefault()}
				onclick={toggleHandleMenu}
			>
				<svg width="10" height="16" viewBox="0 0 10 16" fill="currentColor" aria-hidden="true"><circle cx="3" cy="4" r="1.2" /><circle cx="7" cy="4" r="1.2" /><circle cx="3" cy="8" r="1.2" /><circle cx="7" cy="8" r="1.2" /><circle cx="3" cy="12" r="1.2" /><circle cx="7" cy="12" r="1.2" /></svg>
			</button>
			<!-- "+" inserter -->
			<button
				type="button"
				aria-label="Add block"
				aria-expanded={blockMenu.open && blockMenu.mode === 'add'}
				class="absolute left-5 z-[3] flex h-6 w-6 items-center justify-center rounded-[3px] text-stone-400 transition-colors hover:bg-stone-100 hover:text-stone-700"
				style={`top:${addBtn.top + 2}px`}
				onmousedown={(e) => e.preventDefault()}
				onclick={toggleAddMenu}
			>
				<Icon name="plus" />
			</button>
		{/if}

		{#if blockHandle.open}
			<div
				class="pp-block-menu absolute left-1 z-[7] w-[150px] rounded-[4px] border border-stone-200 bg-card py-1.5"
				style={`top:${blockHandle.top + 30}px`}
				role="menu"
				tabindex="-1"
				aria-label="Block actions"
				onmousedown={(e) => e.preventDefault()}
			>
				<button type="button" role="menuitem" class="flex h-[30px] w-full items-center px-3 text-left text-[13px] text-stone-800 hover:bg-stone-50" onclick={() => moveBlock('up')}>Move up</button>
				<button type="button" role="menuitem" class="flex h-[30px] w-full items-center px-3 text-left text-[13px] text-stone-800 hover:bg-stone-50" onclick={() => moveBlock('down')}>Move down</button>
				<button type="button" role="menuitem" class="flex h-[30px] w-full items-center px-3 text-left text-[13px] text-stone-800 hover:bg-stone-50" onclick={deleteBlock}>Delete</button>
			</div>
		{/if}

		<div
			bind:this={rootEl}
			class={cn('pp-editor-content py-4 pr-5 pl-12 text-[15px] leading-[1.65] text-stone-800 outline-none compact:py-3 compact:pr-4 compact:text-sm',
				compactField ? 'min-h-28' : 'min-h-[310px] sm:min-h-[400px] compact:min-h-[260px] compact:sm:min-h-[320px]')}
			contenteditable="true"
			role="textbox"
			tabindex="0"
			aria-multiline="true"
			aria-label={ariaLabel}
			aria-invalid={invalid}
			spellcheck="true"
		></div>
		{#if contentEmpty}
			<!-- Overlay uses the SAME padding + typography as the editor, so the
			     placeholder's first line lands exactly on the first caret line. -->
			<div
				class="pointer-events-none absolute inset-0 py-4 pr-5 pl-12 text-[15px] leading-[1.65] text-stone-500 select-none compact:py-3 compact:pr-4 compact:text-sm"
				aria-hidden="true"
			>
				<!-- my-2 matches the .pp-p (0.5rem) margin so the text lands on the first caret line. -->
				<p class="my-2">Start typing, or press <span class="font-mono">/</span> for commands…</p>
			</div>
		{/if}
	</div>

	{#if selectedImage}
		<div
			class="pp-inline-toolbar absolute right-3 left-12 z-[6] flex w-fit max-w-[calc(100%-3.75rem)] flex-wrap items-center gap-1 rounded-md border border-stone-200 bg-card p-1 text-xs text-stone-700"
			style:top={`${imageToolbarTop}px`}
			role="group"
			aria-label="Image settings"
		>
			{#each imageAlignments as alignment (alignment.value)}
				<button type="button" class="pp-fmt" aria-label={alignment.label} title={alignment.label}
					aria-pressed={selectedImage.alignment === alignment.value}
					onclick={() => { if (selectedImage?.alignment !== alignment.value) updateImage({ alignment: alignment.value }); }}>
					<Icon name={alignment.icon} />
				</button>
			{/each}
			<label class="ml-1 flex items-center gap-1.5">
				<span>Width</span>
				<input
					bind:this={imageWidthInput}
					type="number"
					min={minImageWidth}
					max={maxImageWidth}
					value={selectedImage.width ?? ''}
					placeholder="Auto"
					aria-label="Image width in pixels"
					class="h-7 w-[4.25rem] rounded-sm border border-stone-200 bg-card px-1.5 outline-none focus-visible:border-primary"
					onchange={(event) => setImageWidth(event.currentTarget)}
					onkeydown={(event) => {
						if (event.key === 'Enter') {
							event.preventDefault();
							setImageWidth(event.currentTarget);
						}
					}}
				/>
				<span aria-hidden="true">px</span>
			</label>
			<Button variant="ghost" size="sm" class="h-7" disabled={selectedImage.width === undefined} onclick={() => updateImage({ width: undefined })}>Reset</Button>
			<Button variant="ghost" size="sm" class="h-7" onclick={openCrop}><Icon name="crop" /> Crop</Button>
			<label class="flex items-center gap-1.5 px-1">
				<span>Alt text</span>
				<input data-image-alt type="text" value={selectedImage.alt}
					class="h-7 w-24 rounded-sm border border-stone-200 bg-card px-1.5 outline-none focus-visible:border-primary"
					onchange={(event) => updateImage({ alt: event.currentTarget.value })}
					onkeydown={(event) => { if (event.key === 'Enter') event.currentTarget.blur(); }} />
			</label>
		</div>
	{/if}
	{#if cropTarget}
		<ImageCropDialog src={cropTarget.src} alt={cropTarget.alt} onApply={applyCrop} onClose={() => { cropTarget = null; }} />
	{/if}

	<!-- Floating selection toolbar (Payload inline-toolbar-popup) -->
	{#if !toolbarOpen && floating.visible}
		<div
			bind:this={floatingEl}
			class="pp-inline-toolbar absolute z-[6] flex items-center gap-0.5 rounded-[4px] border border-stone-200 bg-card p-1"
			style={`left:${floating.left}px; top:${floating.top}px`}
			role="toolbar"
			tabindex="-1"
			aria-label="Formatting"
			onmousedown={(e) => e.preventDefault()}
		>
			<label class="sr-only" for={`${toolbarId}-floating-block-type`}>Block type</label>
			<select
				id={`${toolbarId}-floating-block-type`}
				class="mr-0.5 h-6 rounded-[3px] border border-stone-200 bg-card px-1 text-[12px] text-stone-700 outline-none"
				value={blockType}
				onmousedown={(e) => e.stopPropagation()}
				onchange={(event) => selectBlockType(event.currentTarget.value)}
			>
				{#each blockTypes as option (option.value)}
					<option value={option.value}>{option.label}</option>
				{/each}
			</select>
			<span class="mx-0.5 h-4 w-px bg-stone-200" aria-hidden="true"></span>
			{@render formatButtons()}
			<span class="pp-caret" class:pp-caret-below={floating.below} aria-hidden="true"></span>
		</div>
	{/if}

	<!-- Link editor popover (caret inside a link): URL + edit + remove -->
	{#if linkPopover.visible}
		<div
			class="pp-inline-toolbar absolute z-[6] flex items-center gap-1.5 rounded-[4px] border border-stone-200 bg-card px-2 py-1.5 text-[13px]"
			style={`left:${linkPopover.left}px; top:${linkPopover.top}px`}
			onmousedown={(e) => e.preventDefault()}
			role="toolbar"
			tabindex="-1"
			aria-label="Link"
		>
			<a
				href={linkPopover.url}
				target="_blank"
				rel="noopener noreferrer"
				class="max-w-[220px] truncate text-stone-600 underline underline-offset-2 hover:text-stone-900"
			>
				{linkPopover.url}
			</a>
			<button type="button" class="pp-fmt" aria-label="Edit link" onclick={editLink}>
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" class="h-4 w-4" aria-hidden="true"><path d="M12 20h9" /><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z" /></svg>
			</button>
			<button
				type="button"
				class="pp-fmt"
				aria-label="Remove link"
				onclick={() => editor.dispatchCommand(TOGGLE_LINK_COMMAND, null)}
			>
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" class="h-4 w-4" aria-hidden="true"><path d="M18.4 10.6 21 8a4 4 0 0 0-6-5l-2 2M5.6 13.4 3 16a4 4 0 0 0 6 5l2-2M4 4l16 16" /></svg>
			</button>
		</div>
	{/if}

	<!-- Block menu (Payload slash / add-block popup) -->
	{#if blockMenu.open}
		<div
			class="pp-block-menu absolute z-[7] w-[210px] overflow-y-auto rounded-[4px] border border-stone-200 bg-card py-1.5"
			style={`left:${blockMenu.left}px; top:${blockMenu.top}px; max-height:300px`}
			role="menu"
			tabindex="-1"
			aria-label="Insert block"
			onmousedown={(e) => e.preventDefault()}
		>
			{#each blockMenu.groups as group (group.title)}
				<p class="px-3 pb-0.5 pt-1 text-[10px] text-stone-400">{group.title}</p>
				{#each group.items as item (item.action)}
					{@const idx = flatMenu.findIndex((i) => i.action === item.action)}
					<button
						type="button"
						role="menuitem"
						class={cn(
							'flex h-[30px] w-full items-center gap-2 px-3 text-left text-[13px] text-stone-800',
							idx === blockMenu.active ? 'bg-stone-100' : 'hover:bg-stone-50'
						)}
						onmouseenter={() => (blockMenu = { ...blockMenu, active: idx })}
						onclick={() => chooseBlock(item.action)}
					>
						<span class="flex w-4 justify-center text-stone-400">
							{#if item.action === 'h1' || item.action === 'h2' || item.action === 'h3'}
								<span class="text-[11px] font-semibold">{item.action.toUpperCase()}</span>
							{:else if item.action === 'bullet'}
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
							{:else if item.action === 'number'}
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M10 6h11M10 12h11M10 18h11M4 4v4M3 8h2M4 14h1.5a1 1 0 0 1 .5 1.9L4 18h2" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
							{:else if item.action === 'quote'}
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M6 17h3l2-4V7H5v6h3zm8 0h3l2-4V7h-6v6h3z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" /></svg>
							{:else if item.action === 'code'}
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="m8 8-4 4 4 4m8-8 4 4-4 4" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
							{:else if item.action === 'hr'}
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M3 12h18" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
							{:else if item.action === 'form'}
								<Icon name="form" class="size-4" />
							{:else if item.action === 'image'}
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2" stroke="currentColor" stroke-width="1.6" /><circle cx="9" cy="9" r="2" stroke="currentColor" stroke-width="1.6" /><path d="m21 15-5-5L5 21" stroke="currentColor" stroke-width="1.6" /></svg>
							{:else}
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M5 5h14M5 12h14M5 19h9" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
							{/if}
						</span>
						<span class="truncate">{item.label}</span>
					</button>
				{/each}
			{/each}
			{#if flatMenu.length === 0}
				<p class="px-3 py-2 text-[13px] text-stone-400">No blocks</p>
			{/if}
		</div>
	{/if}
</div>

{#if formPickerOpen}
	<InsertFormPicker onClose={closeFormPicker} onChoose={insertForm} />
{/if}

<style>
	.pp-fmt {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		min-width: 24px;
		height: 24px;
		border-radius: var(--style-radius-s);
		color: var(--theme-elevation-600);
	}
	.pp-fmt:not(:disabled):hover, .pp-fmt:focus-visible {
		background: var(--theme-elevation-100);
		color: var(--theme-elevation-900);
	}
	.pp-fmt[aria-pressed='true'] {
		background: var(--accent);
		color: var(--primary);
	}
	.pp-fmt:disabled {
		opacity: 0.4;
	}
	.pp-inline-toolbar,
	.pp-block-menu {
		border-radius: var(--style-radius-m);
		box-shadow: 0 4px 16px rgb(0 0 0 / 0.1), 0 1px 2px rgb(0 0 0 / 0.06);
	}
	.pp-caret {
		position: absolute;
		left: 20px;
		top: -8px;
		border: 8px solid transparent;
		border-bottom-color: var(--theme-elevation-0);
	}
	.pp-caret-below {
		top: auto;
		bottom: -8px;
		border-bottom-color: transparent;
		border-top-color: var(--theme-elevation-0);
	}
	:global(.pp-editor-content .pp-hr) {
		border: 0;
		border-top: 1px solid var(--theme-elevation-200);
		margin: 1rem 0;
	}
</style>
