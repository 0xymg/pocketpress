<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { Badge } from '$lib/components/ui/badge/index.js';
	import { Button } from '$lib/components/ui/button/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import { Textarea } from '$lib/components/ui/textarea/index.js';
	import { getForm, saveForm, setFormPublished, deleteForm, formError, formEditHref, formSubmissionsHref, formStatus, type ManagedForm } from '$lib/forms';
	import type { FormDefinition } from '$lib/public-forms';
	import { slugify } from '$lib/slugify';
	import { ApiError } from '$lib/api';
	import FormPreview from './FormPreview.svelte';
	import FieldDesigner from './FieldDesigner.svelte';
	import FormTemplates from './FormTemplates.svelte';
	import FormCaptchaSettings from '$lib/components/forms/FormCaptchaSettings.svelte';
	import { fieldRow, fieldValue, groupedRows, type FieldRow } from './form-designer';

	let { id = '' }: { id?: string } = $props();
	const blank = (): FormDefinition => ({ name: '', slug: '', fields: [], submit_label: 'Submit', success_message: 'Thank you for your response.' });
	let entry = $state<ManagedForm | null>(null);
	let draft = $state<FormDefinition>(blank());
	let baseline = $state(JSON.stringify(blank()));
	let rows = $state<FieldRow[]>([]);
	let designer = $state<FieldDesigner>();
	let pendingTemplate = $state<FormDefinition | null>(null);
	let customSlug = false;
	let loading = $state(true);
	let loadError = $state('');
	let busy = $state(false);
	let error = $state('');
	let invalid = $state<Record<string, string>>({});
	let notice = $state('');
	let confirmAction = $state<'unpublish' | 'delete' | null>(null);
	let shareChoice = $state<'url' | 'embed' | 'shortcode'>('url');
	let origin = $state('');
	let copied = $state(false);
	let shareInput = $state<HTMLTextAreaElement | null>(null);
	const definition = $derived<FormDefinition>({ ...draft, fields: rows.map(fieldValue) });
	const dirty = $derived(JSON.stringify(definition) !== baseline);
	const liveURL = $derived(entry?.published && origin ? new URL('/f/' + encodeURIComponent(entry.published.slug), origin).href : '');
	const escapeHTML = (value: string) => value.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
	const shareNames = { url: 'link', embed: 'embed', shortcode: 'shortcode' } as const;
	const shareText = $derived(shareChoice === 'url' ? liveURL : shareChoice === 'shortcode' ? '[form slug="' + (entry?.published?.slug ?? '') + '"]' : `<iframe src="${escapeHTML(liveURL)}" title="${escapeHTML(entry?.published?.name ?? '')}" width="100%" height="600" style="border:0" loading="lazy"></iframe>`);
	const card = 'rounded-lg border border-border bg-card';
	const heading = 'border-b border-border px-4 py-3 text-[13px] font-semibold';
	function applyDefinition(value: FormDefinition) {
		draft = { ...value, steps: value.steps?.map(step => ({ ...step })), fields: [] };
		rows = groupedRows(value.fields.map(fieldRow),draft.steps);
		customSlug = !!value.slug;
	}
	function chooseTemplate(value: FormDefinition) {
		if (dirty) pendingTemplate = value;
		else applyDefinition(value);
	}
	function adopt(form: ManagedForm) {
		entry = form;
		applyDefinition(form.draft);
		baseline = JSON.stringify(definition);
	}
	async function load() {
		loadError = '';
		loading = true;
		try { if (id) adopt((await getForm(id)).form); }
		catch (err) { loadError = formError(err); }
		finally { loading = false; }
	}
	onMount(() => {
		origin = window.location.origin;
		void load();
	});
	beforeNavigate((navigation) => {
		if (dirty && (navigation.willUnload || !confirm('Leave without saving your form changes?'))) navigation.cancel();
	});

	function setName(value: string) {
		draft.name = value;
		if (!customSlug) draft.slug = slugify(value);
	}
	async function recordError(err: unknown) {
		error = formError(err);
		invalid = err instanceof ApiError ? err.details ?? {} : {};
		if (err instanceof ApiError && err.code === 'slug_taken') invalid = { slug: err.message };
		const key = Object.keys(invalid)[0] ?? '';
		const target = { name: 'form-name', slug: 'form-slug', submit_label: 'submit-label', success_message: 'success-message' }[key];
		if (!target) await designer?.focusIssue(key);
		// The fields become editable again after the request finishes.
		await tick();
		if (target) document.getElementById(target)?.focus();
	}
	async function save() {
		if (busy) return;
		busy = true;
		error = '';
		invalid = {};
		notice = '';
		try {
			const { form } = await saveForm(entry?.id ?? '', definition);
			adopt(form);
			notice = form.published ? 'Draft saved. Publish changes when ready.' : 'Draft saved.';
			if (!id) await goto(formEditHref(form.id), { replaceState: true });
		} catch (err) { void recordError(err); }
		finally { busy = false; }
	}
	async function publish(live: boolean) {
		if (!entry || busy || dirty) return;
		busy = true;
		error = '';
		invalid = {};
		notice = '';
		try {
			adopt((await setFormPublished(entry.id, live)).form);
			confirmAction = null;
			notice = live ? 'Form published.' : 'Form unpublished.';
		} catch (err) { void recordError(err); }
		finally { busy = false; }
	}
	async function remove() {
		if (!entry || busy) return;
		busy = true;
		error = '';
		try {
			await deleteForm(entry.id);
			baseline = JSON.stringify(definition);
			await goto('/forms');
		} catch (err) { error = formError(err); }
		finally { busy = false; }
	}
	async function copy() {
		try {
			await navigator.clipboard.writeText(shareText);
			copied = true;
		} catch {
			shareInput?.focus();
			shareInput?.select();
			notice = 'Use your copy shortcut to copy the selection.';
		}
	}
</script>

<svelte:head><title>{entry ? entry.draft.name : 'New form'} · Forms</title></svelte:head>
<header class="mb-5 flex items-end justify-between gap-2 compact:mb-3">
	<div>
		<a href="/forms" class="text-xs text-muted-foreground hover:underline">← Forms</a>
		<h1 class="pp-page-title mt-1">{id ? 'Edit form' : 'New form'}</h1>
	</div>
	{#if !loading && !loadError}
		<div class="flex flex-wrap items-center gap-2" inert={busy}>
			{#if !id && !entry}<FormTemplates onChoose={chooseTemplate} />{/if}
			<FormPreview {definition} />
		</div>
	{/if}
</header>
{#if loading}<p role="status" class="text-sm text-muted-foreground">Loading form…</p>
{:else if loadError}<p role="alert" class="mb-2 text-sm text-destructive">{loadError}</p><Button variant="outline" size="sm" onclick={load}>Retry</Button>
{:else}
	<div class="grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_18rem]">
		<div class="min-w-0 space-y-4" inert={busy}>
			{#if !id && !entry && pendingTemplate}
					<div role="alert" class="flex flex-wrap items-center gap-2 rounded-md border border-border bg-muted/40 p-3 text-[13px]">
						<span class="mr-auto">Replace your unsaved changes with this template?</span>
						<Button size="sm" variant="outline" onclick={() => pendingTemplate = null}>Keep editing</Button>
						<Button size="sm" onclick={() => { if (pendingTemplate) applyDefinition(pendingTemplate); pendingTemplate = null; }}>Use template</Button>
					</div>
			{/if}
			<section class={card}>
				<h2 class={heading}>Form details</h2>
				<div class="grid gap-3 p-4 sm:grid-cols-2">
					<div class="space-y-1.5"><Label for="form-name">Name</Label><Input id="form-name" value={draft.name} maxlength={120} aria-invalid={!!invalid.name} oninput={e => setName(e.currentTarget.value)} /></div>
					<div class="space-y-1.5"><Label for="form-slug">Slug</Label><Input id="form-slug" value={draft.slug} maxlength={100} aria-invalid={!!invalid.slug} disabled={entry?.slug_locked} oninput={e => { customSlug = true; draft.slug = e.currentTarget.value; }} /></div>
				</div>
			</section>
			<FieldDesigner bind:this={designer} bind:rows bind:steps={draft.steps} {invalid} />
			<section class={card}>
				<h2 class={heading}>Submission settings</h2>
				<div class="space-y-3 p-4">
					<div class="space-y-1.5"><Label for="submit-label">Submit button label</Label><Input id="submit-label" maxlength={80} aria-invalid={!!invalid.submit_label} bind:value={draft.submit_label} /></div>
					<div class="space-y-1.5"><Label for="success-message">Success message</Label><Textarea id="success-message" rows={2} maxlength={500} aria-invalid={!!invalid.success_message} bind:value={draft.success_message} /></div>
				</div>
			</section>
		</div>
		<aside class="min-w-0 space-y-4">
			<section class={card}>
				<div class="flex items-center justify-between gap-2 border-b border-border px-4 py-3">
					<h2 class="text-[13px] font-semibold">Publish</h2><Badge variant="outline">{entry ? formStatus(entry) : 'Draft'}</Badge>
				</div>
				<div class="space-y-3 p-4">
					{#if entry}
						<a href={formSubmissionsHref(entry.id)} class="flex items-center justify-between gap-2 text-[13px] hover:underline">Submissions <span class="tabular-nums text-muted-foreground">{entry.submission_count}</span></a>
					{/if}
					<div class="flex flex-wrap gap-2">
						<Button size="sm" variant={entry ? 'outline' : 'primary'} disabled={busy || (!!entry && !dirty)} onclick={save}>Save draft</Button>
						{#if entry && formStatus(entry) !== 'Published'}<Button size="sm" variant="primary" disabled={dirty || busy || !rows.length} onclick={() => publish(true)}>{entry.published ? 'Publish changes' : 'Publish'}</Button>{/if}
					</div>
					{#if dirty}<p class="text-xs text-muted-foreground">Unsaved changes</p>
					{:else if notice}<p role="status" class="text-xs text-muted-foreground">{notice}</p>{/if}
					{#if error}<p role="alert" class="text-xs text-destructive">{error}</p>{/if}
					{#if entry}
						<div class="border-t border-border pt-2">
							{#if confirmAction}
								<p class="mb-2 text-xs">{confirmAction === 'delete' ? 'Permanently delete this form?' : 'Unpublish this form? Shared links will stop accepting responses.'}</p>
								<Button size="sm" variant="destructive" disabled={busy} onclick={() => confirmAction === 'delete' ? remove() : publish(false)}>Confirm {confirmAction}</Button>
								<Button size="sm" variant="ghost" disabled={busy} onclick={() => confirmAction = null}>Cancel</Button>
							{:else}
								{#if entry.published}<Button size="sm" variant="ghost" disabled={busy || dirty} onclick={() => confirmAction = 'unpublish'}>Unpublish</Button>{/if}
								{#if !entry.submission_count}<Button size="sm" variant="ghost" disabled={busy} onclick={() => confirmAction = 'delete'}>Delete form</Button>{/if}
							{/if}
						</div>
					{/if}
				</div>
			</section>
			<section class={card}>
				<div class="p-4"><FormCaptchaSettings value={draft.captcha_provider || 'none'} onChange={value => draft.captcha_provider = value === 'none' ? undefined : value} disabled={busy} /></div>
			</section>
			{#if liveURL}
				<section class={card}>
					<h2 class={heading}>Share form</h2>
					<div class="space-y-3 p-4">
						<div role="group" aria-label="Sharing format" class="flex gap-1">
							{#each ['url','embed','shortcode'] as const as format}
								<Button variant={shareChoice === format ? 'secondary' : 'ghost'} size="sm" aria-pressed={shareChoice === format} onclick={() => { shareChoice = format; copied = false; }}>{format === 'url' ? 'Link' : format === 'embed' ? 'Embed' : 'Shortcode'}</Button>
							{/each}
						</div>
						<Textarea bind:ref={shareInput} aria-label={shareChoice === 'url' ? 'Hosted form URL' : shareChoice === 'embed' ? 'Embed code' : 'Form shortcode'} readonly value={shareText} rows={shareChoice === 'url' ? 2 : 4} class="text-xs" />
						<div class="flex flex-wrap gap-2">
							<Button size="sm" variant="outline" onclick={copy}><Icon name={copied ? 'check' : 'copy'} />{copied ? 'Copied' : 'Copy ' + shareNames[shareChoice]}</Button>
							<Button size="sm" variant="ghost" href={liveURL} target="_blank" rel="noopener noreferrer">Open form</Button>
						</div>
					</div>
				</section>
			{/if}
		</aside>
	</div>
{/if}
