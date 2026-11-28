<script lang="ts">
	import { listAuthors, listCategories, listPosts, listTags, type CustomFieldValue, type CustomFieldType } from '$lib/api';
	import { Button } from '$lib/components/ui/button/index.js';
	import Select from '$lib/components/ui/select/select.svelte';

	let { id, label, type, value, change }: {
		id: string; label: string; type: CustomFieldType; value?: CustomFieldValue;
		change: (value: CustomFieldValue) => void;
	} = $props();
	type Option = { value: string; label: string };
	let options = $state<Option[]>([]);
	let known = $state<Record<string, string>>({});
	let search = $state('');
	let open = $state(false);
	let loading = $state(false);
	let error = $state('');
	let request = 0;
	const multiple = $derived(type === 'relationship' || type === 'taxonomy');
	const selected = $derived(Array.isArray(value) ? value.filter(item => typeof item === 'string') : typeof value === 'string' ? [value] : []);

	async function load(kind: CustomFieldType, query: string) {
		const token = ++request;
		loading = true;
		error = '';
		try {
			let items: Option[];
			if (kind === 'user') {
				items = (await listAuthors()).authors.map(user => ({ value: user.id, label: user.name }));
			} else if (kind === 'taxonomy') {
				const [{ categories }, { tags }] = await Promise.all([listCategories(), listTags()]);
				items = [...categories.map(term => ({value: 'category:' + term.id, label: term.name + ' · Category'})),
					...tags.map(term => ({value: 'tag:' + term.id, label: term.name + ' · Tag'}))];
			} else {
				const pages = listPosts({kind: 'page', search: query || undefined, per_page: 30});
				const posts = kind === 'page_link' ? null : listPosts({kind: 'post', search: query || undefined, per_page: 30});
				const [pageResults, postResults] = await Promise.all([pages, posts]);
				items = [...pageResults.posts.map(entry => ({value: entry.id, label: entry.title + ' · Page'})),
					...(postResults?.posts ?? []).map(entry => ({value: entry.id, label: entry.title + ' · Post'}))];
			}
			if (request !== token) return;
			options = items;
			for (const item of items) known[item.value] = item.label;
		} catch {
			if (request === token) error = 'Unable to load options. Try again.';
		} finally {
			if (request === token) loading = false;
		}
	}
	$effect(() => {
		if (!open) return;
		const kind = type;
		const query = search.trim();
		const timer = setTimeout(() => { void load(kind, query); }, 200);
		return () => { clearTimeout(timer); request++; };
	});
</script>

{#each selected as item (item)}
	<div class="flex min-w-0 items-center justify-between gap-2 rounded-md bg-muted px-2 py-1 text-xs">
		<span class="truncate" title={known[item] ?? item}>{known[item] ?? item}</span>
		<Button variant="ghost" size="sm" onclick={() => change(multiple ? selected.filter(key => key !== item) : null)}>Remove</Button>
	</div>
{/each}
<Button {id} variant="outline" size="sm" aria-expanded={open} onclick={() => open = !open}>{open ? 'Close picker' : multiple ? 'Add reference' : selected.length ? 'Change reference' : 'Choose reference'}</Button>
{#if open}
	<div class="grid gap-2 rounded-md border border-border p-2">
		<input class="rounded border border-border bg-card p-2 text-xs" type="search" aria-label={'Search ' + label} placeholder="Search…" bind:value={search} />
		{#if loading}<p role="status" class="text-xs">Loading…</p>
		{:else if error}<button type="button" class="text-left text-xs underline" onclick={() => load(type, search)}>{error}</button>
		{:else}
			<Select label={'Choose ' + label} value="" items={options.filter(item => !selected.includes(item.value) &&
				(type !== 'user' && type !== 'taxonomy' || item.label.toLowerCase().includes(search.trim().toLowerCase())))}
				onValueChange={(item) => { if (item) change(multiple ? [...selected, item] : item); open = false; }} />
		{/if}
	</div>
{/if}
