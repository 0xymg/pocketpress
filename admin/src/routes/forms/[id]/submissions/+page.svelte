<script lang="ts">
	import { Button } from '$lib/components/ui/button/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { deleteFormSubmission, formEditHref, formError, getForm, listFormSubmissions, type FormSubmission } from '$lib/forms';

	let { data }: { data: { id: string } } = $props();
	let name = $state('');
	let number = $state(1);
	let rows = $state<FormSubmission[]>([]);
	let total = $state(0);
	let pageSize = $state(20);
	let opened = $state('');
	let loading = $state(true);
	let error = $state('');
	let attempt = $state(0);
	let confirmation = $state('');
	let deleting = $state(false);
	let deleteError = $state('');
	const pages = $derived(Math.max(1, Math.ceil(total / pageSize)));
	const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

	$effect(() => {
		const id = data.id;
		number = 1;
		name = '';
		let current = true;
		getForm(id).then(({ form }) => { if (current) name = form.draft.name; }).catch(() => {});
		return () => { current = false; };
	});
	$effect(() => {
		const id = data.id;
		const requested = number;
		attempt;
		let current = true;
		loading = true;
		error = '';
		opened = '';
		confirmation = '';
		deleteError = '';
		listFormSubmissions(id, requested).then((result) => {
			if (!current) return;
			rows = result.submissions;
			total = result.total_items;
			pageSize = result.per_page;
			if (!rows.length && number > 1) number = Math.max(1, Math.ceil(total / pageSize));
			loading = false;
		}).catch((err) => {
			if (current) { error = formError(err); loading = false; }
		});
		return () => { current = false; };
	});

	function answer(value: string | number | boolean | undefined) {
		if (value === true) return 'Yes';
		if (value === false) return 'No';
		if (value === undefined || value === '') return '—';
		return String(value);
	}

	async function remove(row: FormSubmission) {
		if (deleting || confirmation !== row.id) return;
		const formId = data.id;
		deleting = true;
		deleteError = '';
		try {
			await deleteFormSubmission(formId, row.id);
			if (formId !== data.id) return;
			if (rows.length === 1 && number > 1) number--;
			else attempt++;
		} catch (err) {
			if (formId === data.id) deleteError = formError(err);
		} finally { deleting = false; }
	}
</script>

<svelte:head><title>Submissions · Forms</title></svelte:head>
<header class="mb-5 compact:mb-3">
	<nav class="mb-1 flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground" aria-label="Breadcrumb">
		<a href="/forms" class="hover:underline">Forms</a><Icon name="navArrowRight" class="size-3" /><a href={formEditHref(data.id)} class="hover:underline">{name || 'Form editor'}</a>
	</nav>
	<h1 class="pp-page-title">Submissions</h1>
</header>
<section class="max-w-5xl rounded-lg border border-border bg-card">
	{#if loading}<p role="status" class="p-4 text-[13px] text-muted-foreground">Loading submissions…</p>
	{:else if error}
		<div class="flex flex-wrap items-center gap-3 p-4"><p role="alert" class="text-[13px] text-destructive">{error}</p><Button variant="outline" size="sm" onclick={() => attempt++}>Retry</Button></div>
	{:else if !rows.length}<p class="p-5 text-[13px] text-muted-foreground">No submissions yet.</p>
	{:else}
		{#each rows as row (row.id)}
			{@const first = row.schema.fields.find(field => Object.hasOwn(row.values, field.key))}
			<article class="border-b border-border">
				<button type="button" aria-expanded={opened === row.id} aria-controls={'response-' + row.id}
					class="flex w-full flex-wrap items-center gap-2 px-4 py-3 text-left hover:bg-muted/40 compact:py-2"
					disabled={deleting} onclick={() => { opened = opened === row.id ? '' : row.id; confirmation = ''; deleteError = ''; }}>
					<Icon name="navArrowRight" class={opened === row.id ? 'size-3 rotate-90' : 'size-3'} />
					<span class="min-w-0 flex-1 truncate text-[13px] font-medium">{first ? answer(row.values[first.key]) : 'Submission'}</span>
					<time datetime={row.created_at} class="text-xs tabular-nums text-muted-foreground">{dateFormat.format(new Date(row.created_at))}</time>
				</button>
				<div id={'response-' + row.id} hidden={opened !== row.id} class="space-y-4 border-t border-border bg-muted/30 p-4">
					<dl class="space-y-3">
					{#each row.schema.fields as field (field.key)}
						<div class="grid gap-1 sm:grid-cols-[minmax(7rem,30%)_minmax(0,1fr)] sm:gap-4">
							<dt class="break-words text-xs font-medium text-muted-foreground">{field.label}</dt>
							<dd class="whitespace-pre-wrap break-words text-[13px]">{answer(row.values[field.key])}</dd>
						</div>
					{/each}
					</dl>
					{#if confirmation === row.id}
						<div class="flex flex-wrap items-center gap-2">
							<p class="text-xs text-muted-foreground">Permanently delete this response?</p>
							<Button size="sm" variant="destructive" disabled={deleting} onclick={() => remove(row)}>Confirm delete</Button>
							<Button size="sm" variant="ghost" disabled={deleting} onclick={() => confirmation = ''}>Cancel</Button>
						</div>
					{:else}
						<Button size="sm" variant="ghost" onclick={() => confirmation = row.id}>Delete response</Button>
					{/if}
					{#if opened === row.id && deleteError}<p role="alert" class="text-xs text-destructive">{deleteError}</p>{/if}
				</div>
			</article>
		{/each}
		<footer class="flex flex-wrap items-center justify-between gap-2 px-4 py-2 text-xs tabular-nums text-muted-foreground">
			<span>{total} {total === 1 ? 'submission' : 'submissions'}</span>
			{#if pages > 1}
				<div class="flex items-center gap-2">
					<Button size="sm" variant="ghost" disabled={deleting || number <= 1} onclick={() => number--}>Previous</Button>
					<span>{number} / {pages}</span>
					<Button size="sm" variant="ghost" disabled={deleting || number >= pages} onclick={() => number++}>Next</Button>
				</div>
			{/if}
		</footer>
	{/if}
</section>
