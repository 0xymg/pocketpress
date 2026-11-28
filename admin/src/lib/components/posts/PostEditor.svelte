<script lang="ts">
	/**
	 * Shared editor for /posts/new and /posts/[id] (plan section 9 — editor
	 * screen). Both routes are thin wrappers around this component: /posts/new
	 * renders it with no `postId` (a blank, new-post form); /posts/[id] passes
	 * the route param.
	 *
	 * Content is a Lexical rich-text editor (Phase 4): the canonical document is
	 * stored as content_json, and content_html (server-re-sanitized) rides along.
	 *
	 * Status (Phase 6 — plan sections 7 and 9) is driven entirely by the
	 * contextual action bar below, never edited directly: draft/scheduled/
	 * published/archived each show their own action set, and the current
	 * status is surfaced as a read-only Badge. Content changes (Save) are
	 * always separate from status changes (Publish/Schedule/Unpublish/
	 * Archive) — saving never publishes. Scheduling a new post first saves it
	 * as a draft, then uses the same schedule endpoint as existing posts.
	 */
	import { tick, untrack } from 'svelte';
	import { parseDate, type CalendarDate } from '@internationalized/date';
	import { beforeNavigate, goto } from '$app/navigation';
	import { Button } from '$lib/components/ui/button/index.js';
	import Checkbox from '$lib/components/ui/checkbox/checkbox.svelte';
	import { Input } from '$lib/components/ui/input/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Label } from '$lib/components/ui/label/index.js';
	import Select from '$lib/components/ui/select/select.svelte';
	import { Textarea } from '$lib/components/ui/textarea/index.js';
	import { auth } from '$lib/auth.svelte';
	import { Popup, popupItemClass } from '$lib/components/ui/popup/index.js';
	import {
		ApiError,
		archivePost,
		createPost,
		createPreviewToken,
		deletePost,
		duplicatePost,
		getPost,
		listAuthors,
		listCategories,
		listTags,
		publishPost,
		schedulePost,
		unpublishPost,
		updatePost,
		getWorkingDraft,
		saveWorkingDraft,
		previewWorkingDraft,
		publishWorkingDraft,
		scheduleWorkingDraft,
		discardWorkingDraft,
		type WorkingDraft,
		type WorkingDraftResult,
		type Author,
		type Category,
		type PostFull,
		type PostKind,
		type PostRevision,
		type Tag
	} from '$lib/api';
	import { PostEditorState } from '$lib/post-editor-state.svelte';
	import { mediaPicker } from '$lib/media-picker-state.svelte';
	import MediaPicker from '$lib/components/media/MediaPicker.svelte';
	import LexicalEditor, { type InsertedImage } from './LexicalEditor.svelte';
	import EditorLayout from './EditorLayout.svelte';
	import CustomFields from './CustomFields.svelte';
	import { listAgentActivity, listCustomFieldGroups, type AgentActivity, type CustomFieldGroup } from '$lib/api';
	import { convertImportedHTML } from './lexical/import-html';
	import PostStatusBadge from './PostStatusBadge.svelte';
	import PostRevisionHistory from './PostRevisionHistory.svelte';
	import ScheduleDateTime from './ScheduleDateTime.svelte';
	import { submitReview, withdrawReview } from '$lib/api';
	import EditorReview from './EditorReview.svelte';
	import PrepublishChecklist from './PrepublishChecklist.svelte';
	import { prepublishIssues } from './prepublish-checklist';
	import {
		clearDraft,
		draftKey,
		readDraft,
		shouldRestoreDraft,
		writeDraft,
		type DraftForm,
		type DraftSnapshot
	} from '$lib/post-draft';

	let { postId, kind = 'post' }: { postId?: string; kind?: PostKind } = $props();
	const isPage = $derived(kind === 'page');
	const collection = $derived(isPage ? 'Pages' : 'Posts');
	const contentLabel = $derived(isPage ? 'Page' : 'Post');
	const basePath = $derived(isPage ? '/pages' : '/posts');

	function localDraftKey(id?: string | null) {
		return draftKey(id ?? (isPage ? 'new-page' : undefined));
	}

	const formState = new PostEditorState();
	let customFieldGroups = $state<CustomFieldGroup[]>([]);
	let checklistFields = $state<'loading' | 'ready' | 'unavailable'>('loading');
	const checklist = $derived(prepublishIssues(formState, customFieldGroups));
	const publishBlocked = $derived(checklist.some((issue) => issue.required));
	let workingDraft = $state<WorkingDraft | null>(null);
	let publishedPost = $state<PostFull | null>(null);
	let discardConfirming = $state(false);
	let reviewRefresh = $state(0);
	let agentActivity = $state<AgentActivity[]>([]);
	$effect(() => {
		const id = postId;
		agentActivity = [];
		if (!id) return;
		let active = true;
		listAgentActivity(id).then(({ activity }) => {
			if (active) agentActivity = activity;
		}).catch(() => {});
		return () => { active = false; };
	});
	$effect(() => {
		const currentKind = kind;
		let request = 0;
		customFieldGroups = [];
		checklistFields = 'loading';
		async function refreshGroups() {
			const token = ++request;
			try {
				const { groups } = await listCustomFieldGroups(currentKind);
				if (request === token) {
					customFieldGroups = groups;
					checklistFields = 'ready';
				}
			} catch {
				if (request === token) checklistFields = 'unavailable';
			}
		}
		void refreshGroups();
		// An owner can edit the schema in another tab while keeping this draft open.
		window.addEventListener('focus', refreshGroups);
		return () => {
			request++;
			window.removeEventListener('focus', refreshGroups);
		};
	});
	let createdPostId = $state<string | null>(null);
	const activePostId = $derived(postId ?? createdPostId);

	type LoadState = 'pending' | 'success' | 'error';
	// untrack: this only needs postId's *initial* value, to avoid a one-frame
	// flash of the blank new-post form before the load effect below flips it
	// to 'pending'. It's intentionally not reactive to later postId changes.
	let loadState = $state<LoadState>(untrack(() => (postId ? 'pending' : 'success')));
	let loadError = $state('');

	let categories = $state<Category[]>([]);
	let tags = $state<Tag[]>([]);
	let authors = $state<Author[]>([]);
	const authorItems = $derived(authors.map((author) => ({ value: author.id, label: author.name })));

	let saving = $state(false);
	let saveError = $state('');
	let fieldErrors = $state<Record<string, string>>({});
	let savedAt = $state<Date | null>(null);

	let deleting = $state(false);
	let confirmingDelete = $state(false);
	let deleteError = $state('');

	// --- Status actions: publish/unpublish/schedule/archive (Phase 6) --------
	// One shared busy/error pair for all of them — only one can run at a time
	// since they're all behind the same disabled-while-dirty action bar.
	let statusBusy = $state(false);
	let statusError = $state('');
	let publishConfirming = $state(false);
	let schedulePanelOpen = $state(false);
	let scheduleDate = $state<CalendarDate | undefined>();
	let scheduleTime = $state('');
	let scheduleFieldError = $state('');
	let scheduleTrigger: HTMLButtonElement | null = $state(null);
	let scheduleInput: HTMLButtonElement | null = $state(null);
	const scheduleTimeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
	let previewBusy = $state(false);
	let previewError = $state('');
	let previewHintVisible = $state(false);
	let previewApiPath = $state('');

	/** Formats a date for a datetime-local input using the browser's timezone. */
	function toLocalDatetimeInputValue(date: Date): string {
		const pad = (n: number) => String(n).padStart(2, '0');
		return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
	}

	/** Default schedule panel value: now + 1 hour, local time. */
	function defaultScheduleValue(): string {
		return toLocalDatetimeInputValue(new Date(Date.now() + 60 * 60 * 1000));
	}

	function formatLocalDateTime(iso: string): string {
		return new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
	}

	/** Status actions are blocked while the form has unsaved edits — "Save your changes first" (plan brief). Returns false and sets statusError when blocked. */
	function requireClean(): boolean {
		bodyEditor?.flushChanges();
		if (formState.dirty) {
			statusError = 'Save your changes first.';
			return false;
		}
		statusError = '';
		return true;
	}

	async function runStatusOp(op: () => Promise<{ post: PostFull }>) {
		if (!requireClean()) return;
		statusError = '';
		statusBusy = true;
		try {
			const { post } = await op();
			publishedPost = post.status === 'published' ? post : null;
			workingDraft = null;
			formState.markSaved(post);
			loadedUpdatedAt = post.updated_at;
			reviewRefresh++;
			publishConfirming = false;
			schedulePanelOpen = false;
		} catch (err) {
			statusError = describeSaveError(err);
		} finally {
			statusBusy = false;
		}
	}

	function openPublishConfirm() {
		if (!requireClean() || publishBlocked) return;
		schedulePanelOpen = false;
		publishConfirming = true;
	}

	function cancelPublishConfirm() {
		publishConfirming = false;
	}

	async function confirmPublish() {
		const id = activePostId;
		if (!id || publishBlocked) return;
		const draft = workingDraft;
		if (draft) await runStatusOp(() => publishWorkingDraft(id, draft));
		else if (!publishedPost) await runStatusOp(() => publishPost(id));
	}

	async function confirmDiscardDraft() {
		const id = activePostId;
		if (!id || !workingDraft || !requireClean()) return;
		statusBusy = true;
		try {
			await discardWorkingDraft(id, workingDraft);
			discardConfirming = false;
			await loadPost(id);
		} catch (err) {
			statusError = describeSaveError(err);
		} finally {
			statusBusy = false;
		}
	}

	async function handleUnpublish() {
		const id = activePostId;
		if (id) await runStatusOp(() => unpublishPost(id));
	}

	async function handleArchive() {
		const id = activePostId;
		if (id) await runStatusOp(() => archivePost(id));
	}

	// Duplicate (from the "..." menu) — copies the last-saved post and opens the
	// copy, mirroring the posts list's duplicate action.
	let duplicating = $state(false);
	async function handleDuplicate() {
		const id = activePostId;
		if (!id) return;
		statusError = '';
		duplicating = true;
		try {
			const { post } = await duplicatePost(id);
			await goto(`${basePath}/${post.id}`);
		} catch (err) {
			statusError = describeSaveError(err);
		} finally {
			duplicating = false;
		}
	}

	async function openSchedulePanel() {
		if (publishBlocked || (!formState.isNew && !requireClean())) return;
		publishConfirming = false;
		statusError = '';
		const scheduledFor = workingDraft?.scheduled_for ?? formState.scheduledFor;
		const [date, time] = (scheduledFor ? toLocalDatetimeInputValue(new Date(scheduledFor)) : defaultScheduleValue()).split('T');
		scheduleDate = parseDate(date);
		scheduleTime = time;
		scheduleFieldError = '';
		schedulePanelOpen = true;
		await tick();
		scheduleInput?.focus();
	}

	function cancelSchedulePanel() {
		schedulePanelOpen = false;
		scheduleFieldError = '';
		statusError = '';
		scheduleTrigger?.focus();
	}

	async function cancelUpdateSchedule() {
		const id = activePostId;
		if (!id || !workingDraft?.scheduled_for || !requireClean()) return;
		statusBusy = true;
		try {
			loadWorkingDraft(await saveWorkingDraft(id, {}, workingDraft));
			schedulePanelOpen = false;
			reviewRefresh++;
		} catch (err) {
			statusError = describeSaveError(err);
		} finally {
			statusBusy = false;
		}
	}

	async function confirmSchedule() {
		if (saving || statusBusy || publishBlocked || (!formState.isNew && !requireClean())) return;
		bodyEditor?.flushChanges();
		scheduleFieldError = '';
		const scheduleValue = scheduleDate && scheduleTime ? `${scheduleDate}T${scheduleTime}` : '';
		const date = new Date(scheduleValue);
		if (Number.isNaN(date.getTime())) {
			scheduleFieldError = 'Choose a date and time.';
			return;
		}
		if (toLocalDatetimeInputValue(date) !== scheduleValue) {
			scheduleFieldError = 'Choose a time that exists in your timezone.';
			return;
		}
		if (date.getTime() <= Date.now()) {
			scheduleFieldError = 'Scheduled time must be in the future.';
			return;
		}
		statusError = '';
		saveError = '';
		fieldErrors = {};
		statusBusy = true;
		try {
			const id = activePostId ?? await createDraft();
			const payload = { scheduled_for: date.toISOString() };
			if (workingDraft) {
				loadWorkingDraft(await scheduleWorkingDraft(id, workingDraft, payload));
			} else if (!publishedPost) {
				const { post } = await schedulePost(id, payload);
				formState.markSaved(post);
				loadedUpdatedAt = post.updated_at;
			}
			reviewRefresh++;
			schedulePanelOpen = false;
			if (!postId) await goto(`${basePath}/${id}`, { replaceState: true });
		} catch (err) {
			if (formState.isNew) {
				recordSaveError(err);
			} else if (err instanceof ApiError && err.code === 'validation_failed' && err.details?.scheduled_for) {
				scheduleFieldError = err.details.scheduled_for;
			} else {
				statusError = describeSaveError(err);
			}
		} finally {
			statusBusy = false;
		}
	}

	async function handlePreview() {
		const id = activePostId;
		if (!id) return;
		previewError = '';
		previewHintVisible = false;
		previewApiPath = '';
		previewBusy = true;
		try {
			const result = workingDraft ? await previewWorkingDraft(id) : await createPreviewToken(id);
			if (result.preview_url) {
				window.open(result.preview_url, '_blank');
			} else {
				previewHintVisible = true;
				previewApiPath = result.preview_api_path ?? '';
			}
		} catch (err) {
			previewError = describeSaveError(err);
		} finally {
			previewBusy = false;
		}
	}

	// --- Rich-text editor + local autosave (plan section 9) ------------------
	// The editor mounts once the form is ready to show (new post, or after an
	// existing post loads). `editorReloadToken` forces a remount when we replace
	// the document wholesale (i.e. restoring a local draft). `firstReady`
	// distinguishes the initial mount (which sets the dirty baseline) from a
	// post-restore remount (which must keep the form dirty).
	let editorReady = $state(false);
	let bodyEditor = $state<{ flushChanges: () => void }>();
	let moreActionsTrigger = $state<HTMLButtonElement | null>(null);
	let titleInput = $state<HTMLInputElement>();
	let revisionHistoryOpen = $state(false);
	let revisionLoaded = $state(false);
	let firstReady = true;
	let editorReloadToken = $state(0);
	let loadedUpdatedAt: string | null = null;
	let restoreCandidate = $state<DraftSnapshot | null>(null);
	let autosaveTimer: ReturnType<typeof setTimeout> | undefined;

	function hasLocalStorage(): boolean {
		return typeof localStorage !== 'undefined';
	}

	function currentForm(): DraftForm {
		return {
			locale: formState.locale, translateOf: formState.translateOf, metadataText: formState.metadataText,
			title: formState.title,
			slug: formState.slug,
			excerpt: formState.excerpt,
			contentJson: formState.contentJson,
			customFields: { ...formState.customFields },
			contentHtml: formState.contentHtml,
			status: formState.status,
			authorId: formState.authorId,
			categoryIds: [...formState.categoryIds],
			tagIds: [...formState.tagIds],
			featured: formState.featured,
			seoTitle: formState.seoTitle,
			seoDescription: formState.seoDescription,
			noIndex: formState.noIndex,
			canonicalUrl: formState.canonicalUrl,
			coverImage: formState.coverImage,
			ogImage: formState.ogImage
		};
	}

	function maybeOfferRestore() {
		if (!hasLocalStorage()) return;
		const local = readDraft(localStorage, localDraftKey(activePostId));
		const server = formState.isNew ? null : currentForm();
		restoreCandidate = shouldRestoreDraft({ local, server, serverUpdatedAt: loadedUpdatedAt })
			? local
			: null;
	}

	function handleEditorReady(json: string, html: string) {
		if (firstReady) {
			firstReady = false;
			// Fold the editor's own canonical serialization into the baseline so
			// the untouched document doesn't read as dirty on load.
			formState.commitInitialContent(json, html);
			maybeOfferRestore();
			editorReady = true;
		} else {
			// Remount after a restore: the restored values are already in place;
			// just sync the editor's canonical output without re-baselining.
			formState.setContent(json, html);
		}
	}

	function handleEditorChange(json: string, html: string) {
		formState.setContent(json, html);
	}

	function openRevisionHistory() {
		bodyEditor?.flushChanges();
		revisionHistoryOpen = true;
	}

	async function closeRevisionHistory() {
		revisionHistoryOpen = false;
		await tick();
		moreActionsTrigger?.focus();
	}

	async function loadRevisionIntoEditor(revision: PostRevision) {
		formState.title = revision.title;
		formState.excerpt = revision.excerpt;
		let doc = revision;
		if ((!doc.content_json || doc.content_json.trim() === '{}') && doc.content_html.trim()) {
			try { doc = { ...doc, ...convertImportedHTML(doc.content_html) }; } catch { /* Retain the saved body. */ }
		}
		formState.setContent(doc.content_json, doc.content_html);
		if (revision.custom_fields) {
			const cleared = Object.fromEntries(Object.keys(formState.customFields).map((key) => [key, null]));
			formState.customFields = { ...cleared, ...revision.custom_fields };
		}
		editorReloadToken += 1;
		revisionHistoryOpen = false;
		revisionLoaded = true;
		await tick();
		titleInput?.focus();
	}

	function restoreLocalDraft() {
		const draft = restoreCandidate;
		if (!draft) return;
		formState.locale = draft.locale ?? formState.locale;
		formState.translateOf = draft.translateOf ?? '';
		formState.metadataText = draft.metadataText ?? '{}';
		formState.title = draft.title;
		formState.slug = draft.slug;
		formState.excerpt = draft.excerpt;
		if (draft.customFields) formState.customFields = { ...draft.customFields };
		formState.authorId = draft.authorId;
		formState.categoryIds = [...draft.categoryIds];
		formState.tagIds = [...draft.tagIds];
		formState.featured = draft.featured;
		formState.seoTitle = draft.seoTitle;
		formState.seoDescription = draft.seoDescription;
		if (draft.noIndex !== undefined) formState.noIndex = draft.noIndex;
		formState.canonicalUrl = draft.canonicalUrl;
		if (draft.coverImage !== undefined) formState.coverImage = draft.coverImage;
		if (draft.ogImage !== undefined) formState.ogImage = draft.ogImage;
		formState.contentJson = draft.contentJson;
		formState.contentHtml = draft.contentHtml;
		formState.slugTouched = true;
		restoreCandidate = null;
		editorReloadToken += 1;
	}

	function discardLocalDraft() {
		if (hasLocalStorage()) clearDraft(localStorage, localDraftKey(activePostId));
		restoreCandidate = null;
	}

	// Debounced (~2s) local snapshot of the whole form for crash protection.
	// Writes/clears localStorage only (never reactive state), so there's no
	// $effect feedback loop; currentForm() is read untracked since formState.dirty
	// above already registers every field as a dependency.
	$effect(() => {
		const dirty = formState.dirty;
		if (!editorReady) return;
		const form = untrack(() => currentForm());
		const key = localDraftKey(activePostId);
		clearTimeout(autosaveTimer);
		if (!dirty) {
			if (!restoreCandidate && hasLocalStorage()) clearDraft(localStorage, key);
			return;
		}
		autosaveTimer = setTimeout(() => {
			if (!hasLocalStorage()) return;
			const snapshot: DraftSnapshot = { ...form, savedAt: new Date().toISOString() };
			writeDraft(localStorage, key, snapshot);
		}, 2000);
		return () => clearTimeout(autosaveTimer);
	});

	async function loadReferenceData() {
		try {
			const [{ categories: cats }, { tags: allTags }, { authors: allAuthors }] =
				await Promise.all([
					isPage ? { categories: [] } : listCategories(),
					isPage ? { tags: [] } : listTags(),
					listAuthors()
				]);
			categories = cats;
			tags = allTags;
			authors = allAuthors;
		} catch {
			// Reference lists are best-effort — the pickers just render empty
			// and the user can still save with no categories/tags selected.
		}
	}

	function editorDocument(post: PostFull): PostFull {
		if ((!post.content_json || post.content_json.trim() === '{}') && post.content_html.trim()) {
			try {
				return { ...post, ...convertImportedHTML(post.content_html) };
			} catch {
				// Retain older HTML when it cannot be converted for editing.
			}
		}
		return post;
	}

	function loadWorkingDraft(result: WorkingDraftResult) {
		if (!publishedPost) return;
		const editable = editorDocument(result.post);
		const reloadBody = editorReady && editable.content_json !== formState.contentJson;
		workingDraft = result.working_draft;
		formState.loadFromPost({
			...editable, status: 'published', published_at: publishedPost.published_at,
			created_at: publishedPost.created_at, updated_at: workingDraft.updated_at, scheduled_for: null
		});
		loadedUpdatedAt = workingDraft.updated_at;
		if (reloadBody) {
			firstReady = true;
			editorReady = false;
			editorReloadToken++;
		}
	}

	async function loadPost(id: string) {
		loadState = 'pending';
		// Re-arm the editor so its next mount re-baselines against this post.
		firstReady = true;
		editorReady = false;
		restoreCandidate = null;
		loadedUpdatedAt = null;
		try {
			const { post } = await getPost(id);
			if (postId !== id) return;
			if ((post.kind ?? 'post') !== kind) throw new Error(`${contentLabel} not found.`);
			const draft = post.status === 'published' ? await getWorkingDraft(id) : null;
			if (postId !== id) return;
			publishedPost = post.status === 'published' ? post : null;
			workingDraft = null;
			if (draft) loadWorkingDraft(draft);
			else {
				formState.loadFromPost(editorDocument(post));
				loadedUpdatedAt = post.updated_at;
			}
			loadState = 'success';
		} catch (err) {
			if (postId !== id) return;
			loadError = err instanceof Error ? err.message : `Unable to load ${kind}.`;
			loadState = 'error';
		}
	}

	$effect(() => {
		loadReferenceData();
	});

	$effect(() => {
		const currentPostId = postId;
		const defaultAuthorId = auth.user?.id ?? '';
		schedulePanelOpen = false;
		scheduleFieldError = '';
		publishConfirming = false;
		statusError = '';
		revisionHistoryOpen = false;
		revisionLoaded = false;
		discardConfirming = false;
		workingDraft = null;
		publishedPost = null;
		createdPostId = null;
		savedAt = null;
		saveError = '';
		fieldErrors = {};
		previewError = '';
		previewHintVisible = false;
		previewApiPath = '';
		confirmingDelete = false;
		if (currentPostId) {
			loadPost(currentPostId);
		} else {
			// resetForNew() both reads and writes formState's own $state fields
			// (via snapshot(), to set the new dirty baseline). Left untracked,
			// that read would register as a dependency of *this* effect too —
			// and since the effect also just wrote those same fields, it would
			// immediately re-run itself, forever. untrack() runs the reset
			// without registering those internal reads as dependencies, so
			// this effect only re-fires when postId or the default author
			// actually change.
			untrack(() => {
				firstReady = true;
				editorReady = false;
				restoreCandidate = null;
				loadedUpdatedAt = null;
				formState.resetForNew(defaultAuthorId);
			});
		}
	});

	function toggleCategory(id: string) {
		formState.categoryIds = formState.categoryIds.includes(id)
			? formState.categoryIds.filter((c) => c !== id)
			: [...formState.categoryIds, id];
	}

	function toggleTag(id: string) {
		formState.tagIds = formState.tagIds.includes(id)
			? formState.tagIds.filter((t) => t !== id)
			: [...formState.tagIds, id];
	}

	// --- Cover/OG image + inline "insert image" (Phase 4 media browser) ------
	// All three share the one <MediaPicker /> instance below via the
	// mediaPicker singleton — only one can be open at a time anyway.

	async function pickCoverImage() {
		const media = await mediaPicker.pick();
		if (media) formState.coverImage = media;
	}

	function clearCoverImage() {
		formState.coverImage = null;
	}

	async function pickOgImage() {
		const media = await mediaPicker.pick();
		if (media) formState.ogImage = media;
	}

	function clearOgImage() {
		formState.ogImage = null;
	}

	/** Passed as LexicalEditor's onInsertImage — opens the same picker instead of the default URL prompt. */
	async function insertImageFromMediaLibrary(): Promise<InsertedImage | null> {
		const media = await mediaPicker.pick();
		if (!media) return null;
		return { src: media.url, alt: media.alt };
	}

	function formatSavedAt(date: Date): string {
		const hh = String(date.getHours()).padStart(2, '0');
		const mm = String(date.getMinutes()).padStart(2, '0');
		return `Saved ${hh}:${mm}`;
	}

	function describeSaveError(err: unknown): string {
		if (err instanceof ApiError && err.status === 412) {
			return 'Another editor changed this draft. Copy your unsaved edits and reload to see the latest version.';
		}
		if (err instanceof ApiError) return err.message;
		return err instanceof Error ? err.message : `Unable to save ${kind}.`;
	}

	function recordSaveError(err: unknown) {
		if (err instanceof ApiError && err.code === 'validation_failed') {
			fieldErrors = err.details ?? {};
		}
		saveError = describeSaveError(err);
	}

	async function createDraft(): Promise<string> {
		const { post } = await createPost({ ...formState.toPayload(), ...(isPage ? { kind } : {}) });
		if (hasLocalStorage()) clearDraft(localStorage, localDraftKey());
		createdPostId = post.id;
		formState.markSaved(post);
		loadedUpdatedAt = post.updated_at;
		savedAt = new Date();
		return post.id;
	}

	async function handleSave() {
		if (saving || statusBusy) return;
		bodyEditor?.flushChanges();
		saveError = '';
		fieldErrors = {};
		saving = true;
		try {
			let id = activePostId;
			if (id) {
				if (publishedPost) {
					loadWorkingDraft(await saveWorkingDraft(id, formState.toWorkingDraftPatch(), workingDraft));
				} else {
					const { post } = await updatePost(id, { ...formState.toPayload(), expected_status: formState.status });
					formState.markSaved(post);
					loadedUpdatedAt = post.updated_at;
				}
				reviewRefresh++;
				if (hasLocalStorage()) clearDraft(localStorage, localDraftKey(id));
				savedAt = new Date();
			} else {
				id = await createDraft();
			}
			if (!postId) await goto(`${basePath}/${id}`, { replaceState: true });
		} catch (err) {
			recordSaveError(err);
		} finally {
			saving = false;
		}
	}

	async function handleDelete() {
		const id = activePostId;
		if (!id) return;
		deleteError = '';
		deleting = true;
		try {
			await deletePost(id);
			await goto(basePath);
		} catch (err) {
			deleteError = describeSaveError(err);
			deleting = false;
			confirmingDelete = false;
		}
	}

	// Unsaved-changes guard (plan section 9): warn before an in-app
	// navigation and before a full page unload while the form is dirty.
	beforeNavigate((navigation) => {
		if (!formState.dirty) return;
		const confirmed = confirm('You have unsaved changes. Leave without saving?');
		if (!confirmed) navigation.cancel();
	});

	function handleBeforeUnload(event: BeforeUnloadEvent) {
		if (!formState.dirty) return;
		event.preventDefault();
		event.returnValue = '';
	}

	$effect(() => {
		window.addEventListener('beforeunload', handleBeforeUnload);
		return () => window.removeEventListener('beforeunload', handleBeforeUnload);
	});
</script>

{#if postId && loadState === 'pending'}
	<div class="flex min-h-[50vh] items-center justify-center">
		<p class="text-[13px] text-stone-400">Loading {kind}…</p>
	</div>
{:else if postId && loadState === 'error'}
	<div class="flex min-h-[50vh] items-center justify-center">
		<p class="text-[13px] text-destructive">{loadError}</p>
	</div>
{:else}
	<div class="mx-auto max-w-[1320px]">
		<header class="mb-5 compact:mb-3">
			<nav aria-label="Breadcrumb" class="mb-1 text-xs">
				<a href={basePath} class="inline-flex items-center gap-1.5 rounded-sm py-0.5 text-stone-600 underline-offset-2 hover:text-stone-900 hover:underline">
					<svg class="size-3.5" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M12.5 8h-9m0 0 4-4m-4 4 4 4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" /></svg>
					{collection}
				</a>
			</nav>
			<h1 class="pp-page-title">
				{formState.isNew ? `Add New ${contentLabel}` : `Edit ${contentLabel}`}
			</h1>
		</header>

		<EditorLayout
			{kind}
			userId={auth.user?.id ?? 'local'}
			editingLocked={statusBusy || saving}
			invalid={{
				settings: !!(fieldErrors.slug || fieldErrors.author),
				categories: !!fieldErrors.categories,
				tags: !!fieldErrors.tags,
				cover: !!fieldErrors.cover_image,
				seo: !!(fieldErrors.seo_title || fieldErrors.seo_description || fieldErrors.canonical_url || fieldErrors.og_image),
				excerpt: !!fieldErrors.excerpt
			}}
		>
			{#snippet content()}
				{#if restoreCandidate}
					<div
						class="flex flex-wrap items-center justify-between gap-3 rounded-md border border-teal-200 bg-teal-50 px-4 py-3"
						role="status"
					>
						<p class="text-sm text-teal-900">
							Unsaved local draft found — restore it or discard it.
						</p>
						<div class="flex items-center gap-2">
							<Button size="sm" onclick={restoreLocalDraft}>Restore</Button>
							<Button variant="outline" size="sm" onclick={discardLocalDraft}>Discard</Button>
						</div>
					</div>
				{/if}
				{#if revisionLoaded && formState.dirty}
					<p class="rounded-md border border-stone-200 bg-card px-4 py-2.5 text-[13px] text-stone-700" role="status">
						Revision loaded. Save to apply these changes.
					</p>
				{/if}

				<div class="rounded-lg border border-stone-200 bg-card">
					<div class="rounded-t-lg border-b border-stone-100">
						<Label for="post-title" class="sr-only">Title</Label>
						<input
							id="post-title"
							bind:this={titleInput}
							class="block min-h-16 w-full rounded-t-lg border-0 bg-transparent px-4 py-3 text-[21px] leading-tight font-semibold tracking-[-0.035em] text-stone-900 caret-primary outline-none placeholder:text-stone-400 focus-visible:bg-stone-50/60 aria-invalid:bg-destructive/5 sm:min-h-[4.25rem] sm:px-5 sm:text-[24px] compact:min-h-12 compact:px-3.5 compact:py-2 compact:text-[20px] compact:sm:min-h-13 compact:sm:text-[21px]"
							placeholder={`${contentLabel} title`}
							value={formState.title}
							oninput={(event) => formState.setTitle(event.currentTarget.value)}
							aria-invalid={!!fieldErrors.title}
						/>
						{#if fieldErrors.title}
							<p class="px-4 pb-2 text-xs text-destructive">{fieldErrors.title}</p>
						{/if}
					</div>

					<div>
						{#key `${postId ?? 'new'}-${editorReloadToken}`}
							<LexicalEditor
								bind:this={bodyEditor}
								initialJson={formState.contentJson}
								onReady={handleEditorReady}
								onChange={handleEditorChange}
								onInsertImage={insertImageFromMediaLibrary}
								invalid={!!fieldErrors.content_json || !!fieldErrors.content_html}
							/>
						{/key}
						{#if fieldErrors.content_json || fieldErrors.content_html}
							<p class="pb-3 pl-12 text-xs text-destructive">
								{fieldErrors.content_json ?? fieldErrors.content_html}
							</p>
						{/if}
					</div>
				</div>
				{#if agentActivity.length}
					<details class="rounded-lg border border-stone-200 bg-card p-3">
						<summary class="cursor-pointer text-sm font-medium">Agent activity</summary>
						<ul class="mt-2 space-y-1 text-xs text-stone-600">
							{#each agentActivity as entry (entry.id)}
								<li>{entry.agent_name} · {entry.action} · {formatLocalDateTime(entry.created_at)}</li>
							{/each}
						</ul>
					</details>
				{/if}
				<CustomFields {kind} groups={customFieldGroups} values={formState.customFields} errors={fieldErrors}
					change={(key, value) => { formState.customFields[key] = value; }} />
			{/snippet}
			{#snippet panel(id)}
				{#if id === 'settings'}
					<div class="space-y-1.5">
						<Label for="post-slug">Slug</Label>
						<Input
							id="post-slug"
							value={formState.slug}
							oninput={(event) => formState.setSlug(event.currentTarget.value)}
							aria-invalid={!!fieldErrors.slug}
						/>
						{#if fieldErrors.slug}
							<p class="text-xs text-destructive">{fieldErrors.slug}</p>
						{/if}
					</div>

					<div class="space-y-1.5">
						<span class="text-[13px] font-medium text-stone-700">Author</span>
						<Select
							label="Author"
							placeholder="Select author"
							items={authorItems}
							value={formState.authorId}
							onValueChange={(value) => { formState.authorId = value; }}
							invalid={!!fieldErrors.author}
							triggerClass="h-9 w-full px-2.5 text-[13px]"
						/>
						{#if fieldErrors.author}
							<p class="text-xs text-destructive">{fieldErrors.author}</p>
						{/if}
					</div>
					{#if !isPage}
						<label class="flex items-center gap-2 text-[13px] text-stone-700">
							<Checkbox bind:checked={formState.featured} />
							Featured
						</label>
					{/if}
				{:else if id === 'categories'}
					<div class="space-y-2">
						{#if categories.length === 0}
							<p class="text-xs text-stone-400">No categories yet.</p>
						{/if}
						{#each categories as category (category.id)}
							<label class="flex items-center gap-2 text-[13px] text-stone-700">
								<Checkbox
									checked={formState.categoryIds.includes(category.id)}
									onCheckedChange={() => toggleCategory(category.id)}
								/>
								{category.name}
							</label>
						{/each}
						{#if fieldErrors.categories}
							<p class="text-xs text-destructive">{fieldErrors.categories}</p>
						{/if}
					</div>
				{:else if id === 'tags'}
					<div class="space-y-2">
						{#if tags.length === 0}
							<p class="text-xs text-stone-400">No tags yet.</p>
						{/if}
						{#each tags as tag (tag.id)}
							<label class="flex items-center gap-2 text-[13px] text-stone-700">
								<Checkbox
									checked={formState.tagIds.includes(tag.id)}
									onCheckedChange={() => toggleTag(tag.id)}
								/>
								{tag.name}
							</label>
						{/each}
						{#if fieldErrors.tags}
							<p class="text-xs text-destructive">{fieldErrors.tags}</p>
						{/if}
					</div>
				{:else if id === 'cover'}
					<div class="space-y-2">
						{#if formState.coverImage}
							<div class="flex items-center gap-3 rounded-[4px] border border-stone-200 p-2">
								<img
									src={formState.coverImage.url}
									alt={formState.coverImage.alt}
									class="h-11 w-11 shrink-0 rounded-[3px] border border-stone-100 object-cover"
								/>
								<div class="min-w-0 flex-1">
									<p class="truncate text-[13px] text-stone-800">
										{formState.coverImage.alt || 'Cover image'}
									</p>
									<button
										type="button"
										onclick={pickCoverImage}
										data-cover-picker
										class="text-[12px] text-stone-500 underline-offset-2 hover:text-stone-800 hover:underline"
									>
										Change cover image
									</button>
								</div>
								<button
									type="button"
									aria-label="Remove cover image"
									onclick={clearCoverImage}
									class="flex h-6 w-6 shrink-0 items-center justify-center rounded-[3px] text-stone-400 hover:bg-stone-100 hover:text-stone-700"
								>
									<svg width="15" height="15" viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M14 6 6 14M6 6l8 8" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" /></svg>
								</button>
							</div>
						{:else}
							<button
								type="button"
								onclick={pickCoverImage}
								class="flex w-full flex-col items-center gap-1.5 rounded-[4px] border border-dashed border-stone-200 px-3 py-5 text-[13px] text-stone-500 hover:border-stone-300 hover:bg-stone-50"
							>
								<svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2" stroke="currentColor" stroke-width="1.6" /><circle cx="9" cy="9" r="2" stroke="currentColor" stroke-width="1.6" /><path d="m21 15-5-5L5 21" stroke="currentColor" stroke-width="1.6" /></svg>
								<span>Pick cover image</span>
							</button>
						{/if}
						{#if fieldErrors.cover_image}
							<p class="text-xs text-destructive">{fieldErrors.cover_image}</p>
						{/if}
					</div>
				{:else if id === 'seo'}
					<figure class="space-y-2 rounded-md border border-stone-200 bg-stone-50/60 p-3">
						<figcaption class="text-xs font-medium text-muted-foreground">Search result preview</figcaption>
						{#if formState.canonicalUrl.trim()}
							<p class="truncate text-xs text-muted-foreground">{formState.canonicalUrl.trim()}</p>
						{/if}
						<p class="line-clamp-2 break-words text-sm font-semibold text-primary">
							{formState.seoTitle.trim() || formState.title.trim() || `Untitled ${contentLabel.toLowerCase()}`}
						</p>
						<p class="line-clamp-3 break-words text-xs leading-relaxed text-muted-foreground">
							{formState.seoDescription.trim() || formState.excerpt.trim() || 'Add a description or excerpt to preview it here.'}
						</p>
					</figure>
					<div class="space-y-3">
						<div class="space-y-1.5">
							<Label for="seo-title">SEO title</Label>
							<Input
								id="seo-title"
								maxlength={70}
								placeholder="Use the entry title"
								bind:value={formState.seoTitle}
								aria-invalid={!!fieldErrors.seo_title}
							/>
							<p class="text-right text-xs text-stone-400">{formState.seoTitle.length}/70</p>
							{#if fieldErrors.seo_title}
								<p class="text-xs text-destructive">{fieldErrors.seo_title}</p>
							{/if}
						</div>
						<div class="space-y-1.5">
							<Label for="seo-description">SEO description</Label>
							<Textarea
								id="seo-description"
								maxlength={170}
								placeholder="Use the excerpt"
								bind:value={formState.seoDescription}
								aria-invalid={!!fieldErrors.seo_description}
							/>
							<p class="text-right text-xs text-stone-400">
								{formState.seoDescription.length}/170
							</p>
							{#if fieldErrors.seo_description}
								<p class="text-xs text-destructive">{fieldErrors.seo_description}</p>
							{/if}
						</div>
						<div class="space-y-1.5">
							<Label for="canonical-url">Canonical URL</Label>
							<Input
								id="canonical-url"
								type="url"
								bind:value={formState.canonicalUrl}
								aria-invalid={!!fieldErrors.canonical_url}
							/>
							{#if fieldErrors.canonical_url}
								<p class="text-xs text-destructive">{fieldErrors.canonical_url}</p>
							{/if}
						</div>
					</div>
					<div class="flex items-start gap-2.5 border-t border-stone-100 pt-3">
						<Checkbox id="seo-noindex" bind:checked={formState.noIndex} aria-describedby="seo-noindex-help" />
						<div class="space-y-1">
							<Label for="seo-noindex">Exclude from search indexing</Label>
							<p id="seo-noindex-help" class="text-xs leading-relaxed text-muted-foreground">
								Removes this entry from the sitemap. Connected sites can use the noindex setting while keeping the entry public.
							</p>
						</div>
					</div>
					<div class="space-y-2">
						<span class="text-[13px] text-stone-500">OG image</span>
						{#if formState.ogImage}
							<div class="flex items-center gap-3 rounded-[4px] border border-stone-200 p-2">
								<img
									src={formState.ogImage.url}
									alt={formState.ogImage.alt}
									class="h-11 w-11 shrink-0 rounded-[3px] border border-stone-100 object-cover"
								/>
								<div class="min-w-0 flex-1">
									<p class="truncate text-[13px] text-stone-800">
										{formState.ogImage.alt || 'OG image'}
									</p>
									<button
										type="button"
										onclick={pickOgImage}
										class="text-[12px] text-stone-500 underline-offset-2 hover:text-stone-800 hover:underline"
									>
										Change OG image
									</button>
								</div>
								<button
									type="button"
									aria-label="Remove OG image"
									onclick={clearOgImage}
									class="flex h-6 w-6 shrink-0 items-center justify-center rounded-[3px] text-stone-400 hover:bg-stone-100 hover:text-stone-700"
								>
									<svg width="15" height="15" viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M14 6 6 14M6 6l8 8" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" /></svg>
								</button>
							</div>
						{:else}
							<button
								type="button"
								onclick={pickOgImage}
								class="flex w-full flex-col items-center gap-1.5 rounded-[4px] border border-dashed border-stone-200 px-3 py-5 text-[13px] text-stone-500 hover:border-stone-300 hover:bg-stone-50"
							>
								<svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2" stroke="currentColor" stroke-width="1.6" /><circle cx="9" cy="9" r="2" stroke="currentColor" stroke-width="1.6" /><path d="m21 15-5-5L5 21" stroke="currentColor" stroke-width="1.6" /></svg>
								<span>Pick OG image</span>
							</button>
						{/if}
						{#if !isPage && !formState.ogImage}
							<p class="text-xs text-muted-foreground">Uses the cover image by default.</p>
						{/if}
						{#if fieldErrors.og_image}
							<p class="text-xs text-destructive">{fieldErrors.og_image}</p>
						{/if}
					</div>
				{:else if id === 'excerpt'}
				<div class="mb-4 grid gap-3 sm:grid-cols-2">
					<div class="space-y-1.5">
						<Label for="post-locale">Locale</Label>
						<Input id="post-locale" bind:value={formState.locale} aria-invalid={!!fieldErrors.locale} />
						{#if fieldErrors.locale}<p class="text-xs text-destructive">{fieldErrors.locale}</p>{/if}
					</div>
					<div class="space-y-1.5">
						<Label for="post-translate-of">Translation of (post ID)</Label>
						<Input id="post-translate-of" bind:value={formState.translateOf} aria-invalid={!!fieldErrors.translate_of} />
						{#if fieldErrors.translate_of}<p class="text-xs text-destructive">{fieldErrors.translate_of}</p>{/if}
					</div>
				</div>
				<div class="mb-4 space-y-1.5">
					<Label for="post-metadata">Custom metadata</Label>
					<Textarea id="post-metadata" bind:value={formState.metadataText} aria-invalid={!!fieldErrors.metadata} />
					{#if fieldErrors.metadata}<p class="text-xs text-destructive">{fieldErrors.metadata}</p>{/if}
				</div>
					<Label for="post-excerpt" class="sr-only">Excerpt</Label>
					<Textarea
						id="post-excerpt"
						class="min-h-24"
						bind:value={formState.excerpt}
						aria-invalid={!!fieldErrors.excerpt}
					/>
					{#if fieldErrors.excerpt}
						<p class="text-xs text-destructive">{fieldErrors.excerpt}</p>
					{/if}
				{/if}
			{/snippet}
			{#snippet publishActions()}
				{#if formState.status === 'draft' || formState.status === 'scheduled' || workingDraft}
					<Button
						bind:ref={scheduleTrigger}
						variant="outline"
						size="sm"
						aria-expanded={schedulePanelOpen}
						aria-controls={schedulePanelOpen ? 'publish-schedule' : undefined}
						disabled={saving || statusBusy || publishBlocked || (!formState.isNew && formState.dirty)}
						onclick={schedulePanelOpen ? cancelSchedulePanel : openSchedulePanel}
					>
						{formState.status === 'scheduled' || workingDraft?.scheduled_for ? 'Edit schedule…' : 'Schedule…'}
					</Button>
				{/if}

				{#if !formState.isNew}
					<!-- Secondary post actions -->
					<Popup align="right">
						{#snippet trigger(toggle, open)}
							<Button
								bind:ref={moreActionsTrigger}
								variant="outline"
								size="icon"
								aria-haspopup="menu"
								aria-expanded={open}
								aria-label="More actions"
								disabled={saving || statusBusy}
								onclick={toggle}
							>
								<Icon name="moreHoriz" class="rotate-90" />
							</Button>
						{/snippet}
						{#snippet children(close)}
							<button type="button" class={popupItemClass} onclick={() => { close(); openRevisionHistory(); }}>Revision history</button>
							{#if formState.status === 'draft'}
								<button type="button" class={popupItemClass} disabled={formState.dirty || statusBusy} onclick={() => { close(); handleArchive(); }}>Archive</button>
							{:else if formState.status === 'scheduled'}
								<button type="button" class={popupItemClass} disabled={formState.dirty || statusBusy || publishBlocked} onclick={() => { close(); confirmPublish(); }}>Publish now</button>
								<button type="button" class={popupItemClass} disabled={formState.dirty || statusBusy} onclick={() => { close(); handleUnpublish(); }}>Back to draft</button>
								<button type="button" class={popupItemClass} disabled={formState.dirty || statusBusy} onclick={() => { close(); handleArchive(); }}>Archive</button>
							{:else if formState.status === 'published'}
								{#if workingDraft}
									{#if workingDraft.scheduled_for}
										<button type="button" class={popupItemClass} disabled={formState.dirty || statusBusy} onclick={() => { close(); cancelUpdateSchedule(); }}>Cancel update schedule</button>
									{/if}
									<button type="button" class={popupItemClass} disabled={formState.dirty || statusBusy} onclick={() => { close(); discardConfirming = true; }}>Discard draft</button>
								{:else}
									<button type="button" class={popupItemClass} disabled={formState.dirty || statusBusy} onclick={() => { close(); handleUnpublish(); }}>Unpublish</button>
									<button type="button" class={popupItemClass} disabled={formState.dirty || statusBusy} onclick={() => { close(); handleArchive(); }}>Archive</button>
								{/if}
							{/if}
							<button type="button" class={popupItemClass} disabled={duplicating} onclick={() => { close(); handleDuplicate(); }}>Duplicate</button>
							<button type="button" class={popupItemClass} onclick={() => { close(); confirmingDelete = true; }}>Delete</button>
						{/snippet}
					</Popup>
				{/if}
			{/snippet}
			{#snippet publish()}
				<div class="space-y-2 px-3.5 py-3 text-[13px] compact:px-2.5 compact:py-2 compact:text-xs">
					<div class="flex items-baseline justify-between gap-3">
						<span class="text-stone-600">Status</span>
						<PostStatusBadge status={formState.status} />
					</div>
					{#if formState.status === 'scheduled' && formState.scheduledFor}
						<div class="flex items-baseline justify-between gap-3">
							<span class="text-stone-600">Scheduled for</span>
							<span class="text-right text-xs font-medium tabular-nums text-stone-800">{formatLocalDateTime(formState.scheduledFor)}</span>
						</div>
					{/if}
					{#if formState.publishedAt}
						<div class="flex items-baseline justify-between gap-3">
							<span class="text-stone-600">Published</span>
							<span class="text-right text-xs font-medium tabular-nums text-stone-800">{formatLocalDateTime(formState.publishedAt)}</span>
						</div>
					{/if}
					{#if publishedPost}
						<div class="border-t border-stone-100 pt-2">
							{#if workingDraft?.scheduled_for}
								<p class="font-medium text-stone-800">Update scheduled</p>
								<time class="text-xs text-stone-600" datetime={workingDraft.scheduled_for}>{formatLocalDateTime(workingDraft.scheduled_for)}</time>
								{#if formState.dirty}<p class="mt-1 text-xs text-stone-600">Saving these edits clears the schedule. Choose a new time after saving.</p>{/if}
							{:else if workingDraft}
								<p class="font-medium text-stone-800">Unpublished changes</p>
								<p class="text-xs text-stone-600">Publish this draft to update the live {kind}.</p>
							{:else}
								<p class="text-xs text-stone-600">Save edits as a draft while the current {kind} stays live.</p>
							{/if}
						</div>
					{/if}
					{#if formState.updatedAt}
						<div class="flex items-baseline justify-between gap-3">
							<span class="text-stone-600">Last Modified</span>
							<span class="text-right text-xs font-medium tabular-nums text-stone-800">{formatLocalDateTime(formState.updatedAt)}</span>
						</div>
					{/if}
					{#if formState.createdAt}
						<div class="flex items-baseline justify-between gap-3">
							<span class="text-stone-600">Created</span>
							<span class="text-right text-xs font-medium tabular-nums text-stone-800">{formatLocalDateTime(formState.createdAt)}</span>
						</div>
					{/if}
				</div>
				{#if formState.status !== 'archived'}
					<PrepublishChecklist issues={checklist} fieldStatus={checklistFields} />
				{/if}
				<div class="flex flex-wrap items-center gap-2 border-t border-stone-100 bg-stone-50/60 px-3.5 py-3 last:rounded-b-lg compact:px-2.5 compact:py-2">
					{#if savedAt}
						<span class="w-full text-xs text-stone-600" role="status">{formatSavedAt(savedAt)}</span>
					{/if}

					{#if !formState.isNew && formState.status !== 'archived'}
						<Button variant="outline" size="sm" disabled={previewBusy || saving || statusBusy || (!!publishedPost && formState.dirty)} onclick={handlePreview}>
							{previewBusy ? 'Preparing…' : workingDraft ? 'Preview draft' : 'Preview'}
						</Button>
					{/if}

					{#if !formState.isNew && (formState.status === 'draft' || workingDraft)}
						{#if publishConfirming}
							<span class="text-xs text-stone-600">{workingDraft ? 'Publish these changes now?' : 'Publish now?'}</span>
							<Button variant="primary" size="sm" disabled={statusBusy || publishBlocked || formState.dirty} onclick={confirmPublish}>
								{statusBusy ? 'Publishing…' : 'Confirm'}
							</Button>
							<Button variant="outline" size="sm" disabled={statusBusy} onclick={cancelPublishConfirm}>
								Cancel
							</Button>
						{:else}
							<Button
								variant="primary"
								size="sm"
								disabled={formState.dirty || statusBusy || saving || publishBlocked}
								onclick={openPublishConfirm}
							>
								{workingDraft ? 'Publish changes' : 'Publish'}
							</Button>
						{/if}
					{/if}

					{#if formState.status === 'archived'}
						<Button variant="primary" size="sm" disabled={statusBusy} onclick={handleUnpublish}>
							{statusBusy ? 'Restoring…' : 'Restore to draft'}
						</Button>
					{:else}
						<Button
							variant={workingDraft || (formState.status === 'draft' && !formState.isNew) ? 'outline' : 'primary'}
							disabled={saving || statusBusy || (!!publishedPost && !formState.dirty)}
							onclick={handleSave}
						>
							{saving ? 'Saving…' : formState.status === 'draft' || publishedPost ? 'Save draft' : 'Update'}
						</Button>
					{/if}
				</div>
				{#if activePostId && (formState.status === 'draft' || (workingDraft && !workingDraft.scheduled_for))}
					{#key `${activePostId}-${reviewRefresh}`}
						<EditorReview id={activePostId} disabled={formState.dirty || saving || statusBusy} />
						{#if !publishedPost && !isPage}
							{#if formState.reviewStatus === 'pending'}
								<Button variant="outline" size="sm" disabled={formState.dirty || saving || statusBusy} onclick={() => runStatusOp(() => withdrawReview(activePostId!))}>Withdraw approval request</Button>
							{:else if formState.reviewStatus === 'approved'}
								<p class="text-xs text-muted-foreground">Approved to publish</p>
							{:else}
								<Button variant="outline" size="sm" disabled={formState.dirty || saving || statusBusy} onclick={() => runStatusOp(() => submitReview(activePostId!))}>Request post approval</Button>
							{/if}
						{/if}
					{/key}
				{/if}

				{#if discardConfirming}
					<div class="flex flex-wrap items-center gap-2 px-3.5 py-3 text-xs">
						<p class="w-full text-stone-600">Discard this draft and return to the live {kind}?</p>
						<Button variant="destructive" size="sm" disabled={statusBusy || formState.dirty} onclick={confirmDiscardDraft}>Confirm discard</Button>
						<Button variant="outline" size="sm" disabled={statusBusy} onclick={() => (discardConfirming = false)}>Cancel</Button>
					</div>
				{/if}

				{#if confirmingDelete}
					<div class="flex flex-wrap items-center gap-2 px-3.5 pb-3 text-xs">
						<span class="text-stone-600">Delete this {kind} permanently?</span>
						<Button variant="destructive" size="sm" disabled={deleting} onclick={handleDelete}>
							{deleting ? 'Deleting…' : 'Confirm delete'}
						</Button>
						<Button variant="outline" size="sm" disabled={deleting} onclick={() => (confirmingDelete = false)}>
							Cancel
						</Button>
					</div>
				{/if}

				{#if formState.dirty && !formState.isNew && formState.status !== 'archived'}
					<p class="px-3.5 pb-3 text-xs text-stone-400">
						Save your changes first to publish, schedule, unpublish or archive.
					</p>
				{/if}
				{#if statusError}
					<p class="px-3.5 pb-3 text-xs text-destructive" role="alert">
						{statusError}
					</p>
				{/if}
				{#if saveError}
					<p class="px-3.5 pb-3 text-xs text-destructive" role="alert">{saveError}</p>
				{/if}
				{#if deleteError}
					<p class="px-3.5 pb-3 text-xs text-destructive">{deleteError}</p>
				{/if}
				{#if previewError}
					<p class="px-3.5 pb-3 text-xs text-destructive">{previewError}</p>
				{/if}
				{#if previewHintVisible}
					<p class="px-3.5 pb-3 text-xs text-stone-500">
						Set a preview URL template in
						<a href="/settings/api" class="text-primary underline">Settings → API &amp; Preview</a>.
						{#if previewApiPath}
							<a href={previewApiPath} target="_blank" rel="noopener noreferrer" class="mt-1 block text-primary underline">Open draft JSON</a>
						{/if}
					</p>
				{/if}

				{#if schedulePanelOpen}
					<div id="publish-schedule" class="px-3.5 pb-3">
						<div class="space-y-3 rounded-md border border-stone-200 bg-stone-50 p-3">
							<ScheduleDateTime
								bind:date={scheduleDate}
								bind:time={scheduleTime}
								bind:dateTrigger={scheduleInput}
								timezone={scheduleTimeZone}
								disabled={statusBusy}
								error={scheduleFieldError}
							/>
							<div class="flex flex-wrap gap-2">
								<Button size="sm" disabled={saving || statusBusy || publishBlocked || (!formState.isNew && formState.dirty)} onclick={confirmSchedule}>
									{statusBusy ? 'Scheduling…' : 'Confirm schedule'}
								</Button>
								<Button variant="outline" size="sm" disabled={statusBusy} onclick={cancelSchedulePanel}>
									Cancel
								</Button>
							</div>
						</div>
					</div>
				{/if}
			{/snippet}
		</EditorLayout>
	</div>

	<MediaPicker />
	{#if revisionHistoryOpen && activePostId}
		<PostRevisionHistory
			postId={activePostId}
			current={{ title: formState.title, excerpt: formState.excerpt, content_html: formState.contentHtml }}
			dirty={formState.dirty}
			restoreBlocked={restoreCandidate
				? 'Resolve the local draft before restoring a saved revision.'
				: formState.status === 'archived' ? `Move this ${kind} to draft before restoring a revision.` : ''}
			onClose={closeRevisionHistory}
			onRestore={loadRevisionIntoEditor}
		/>
	{/if}
{/if}
