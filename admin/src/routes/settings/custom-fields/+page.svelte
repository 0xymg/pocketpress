<script lang="ts">
	import { onMount } from 'svelte';
	import { listCustomFieldGroups, saveCustomFieldGroup, ApiError, type CustomFieldDefinition, type CustomFieldGroup, type CustomFieldGroupKind, type PostKind } from '$lib/api';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Card } from '$lib/components/ui/card/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import Select from '$lib/components/ui/select/select.svelte';
	import MediaPicker from '$lib/components/media/MediaPicker.svelte';
	import { auth } from '$lib/auth.svelte';

	import FieldDefinitions from '$lib/components/posts/FieldDefinitions.svelte';

	const contentTypeLabels: Record<CustomFieldGroupKind, string> = {
		page: 'Pages', post: 'Posts', both: 'Posts and pages'
	};
	const contentTypes = Object.entries(contentTypeLabels).map(([value, label]) => ({ value, label }));
	let groups = $state<CustomFieldGroup[]>([]);
	let id = $state('');
	let name = $state('');
	let initialKind: PostKind = 'page';
	let kind = $state<CustomFieldGroupKind>('page');
	let rows = $state<CustomFieldDefinition[]>([]);
	let loading = $state(true);
	let loadError = $state('');
	let saving = $state(false);
	let error = $state('');
	let saved = $state(false);
	const isOwner = $derived(auth.user?.role === 'owner');
	const control = 'shadow-none focus-visible:ring-0';
	const selectControl = 'h-[var(--field-height)] w-full px-3 text-[length:var(--control-font-size)] font-normal';
	const savedGroup = $derived(groups.find((group) => group.id === id));
	const groupTitle = $derived(savedGroup?.name ?? 'New group');
	const scopeOptions = $derived(savedGroup
		? contentTypes.filter(({ value }) => value === savedGroup.kind || value === 'both')
		: contentTypes);

	function edit(group?: CustomFieldGroup) {
		id = group?.id ?? '';
		name = group?.name ?? '';
		kind = group?.kind ?? initialKind;
		rows = group ? JSON.parse(JSON.stringify(group.fields)) : [{ key: '', label: '', type: 'text', required: false }];
		error = '';
		saved = false;
	}

	onMount(() => {
		if (!isOwner) return;
		initialKind = new URLSearchParams(window.location.search).get('kind') === 'post' ? 'post' : 'page';
		edit();
		void loadGroups();
	});

	async function loadGroups() {
		loading = true;
		loadError = '';
		try {
			groups = (await listCustomFieldGroups()).groups;
		} catch (err) {
			loadError = err instanceof Error ? err.message : 'Unable to load custom fields.';
		} finally {
			loading = false;
		}
	}

	function prepareField(field: CustomFieldDefinition): CustomFieldDefinition {
		return {
			...field,
			options: field.options?.map(value => value.trim()).filter(Boolean),
			fields: field.fields?.map(prepareField),
			layouts: field.layouts?.map(layout => ({ ...layout, fields: layout.fields.map(prepareField) }))
		};
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (saving || loading || loadError || !rows.length) return;
		error = '';
		saved = false;
		saving = true;
		try {
			const fields = rows.map(prepareField);
			const { group } = await saveCustomFieldGroup({ id, kind, name, fields });
			groups = id ? groups.map((item) => item.id === group.id ? group : item) : [...groups, group];
			edit(group);
			saved = true;
		} catch (err) {
			error = err instanceof ApiError && err.details && typeof err.details === 'object'
				? Object.values(err.details).join(' ') : err instanceof Error ? err.message : 'Unable to save field group.';
		} finally {
			saving = false;
		}
	}
</script>

<svelte:head><title>Custom Fields</title></svelte:head>

<div class="max-w-6xl">
	<header class="mb-6 pt-1 compact:mb-4">
		<h1 class="pp-page-title">Custom Fields</h1>
		<p class="mt-1.5 text-[13px] leading-5 text-muted-foreground">Define the fields editors can fill in on posts and pages.</p>
	</header>

	{#if isOwner}
		<div class="grid min-w-0 items-start gap-4 xl:grid-cols-[15rem_minmax(0,1fr)]">
			<Card>
				<header class="flex items-center justify-between gap-2 border-b border-stone-200 px-4 py-3">
					<h2 class="text-[13px] font-semibold">Field groups</h2>
					<Button size="sm" variant="outline" onclick={() => edit()} disabled={loading || saving || !!loadError}>
						<Icon name="plus" /> New group
					</Button>
				</header>
				{#if loading}
					<p role="status" class="px-4 py-5 text-[13px] text-stone-500">Loading groups…</p>
				{:else if loadError}
					<div class="space-y-3 p-4">
						<p role="alert" class="text-[13px] text-destructive">{loadError}</p>
						<Button size="sm" variant="outline" onclick={loadGroups}>Retry</Button>
					</div>
				{:else if groups.length}
					<ul class="space-y-1 p-2">
						{#each groups as group (group.id)}
							<li>
								<button type="button" aria-pressed={id === group.id} disabled={saving} onclick={() => edit(group)}
									class="flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-foreground compact:py-1.5 outline-none hover:bg-stone-50 focus-visible:bg-accent focus-visible:underline aria-pressed:bg-accent aria-pressed:text-accent-foreground disabled:opacity-50">
									<Icon name="folder" />
									<span class="min-w-0 grow">
										<span class="block truncate text-[13px] font-medium" title={group.name}>{group.name}</span>
									<span class="block mt-0.5 text-xs text-muted-foreground">{contentTypeLabels[group.kind]} · {group.fields.length} {group.fields.length === 1 ? 'field' : 'fields'}</span>
									</span>
									<Icon name="navArrowRight" class="size-3.5" />
								</button>
							</li>
						{/each}
					</ul>
				{:else}
					<p class="px-4 py-5 text-[13px] text-stone-500">No field groups yet.</p>
				{/if}
			</Card>

			{#if !loading && !loadError}
				<Card class="min-w-0">
					<header class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3 compact:py-2.5">
						<h2 class="min-w-0 break-words text-[13px] font-semibold">{groupTitle}</h2>
						{#if saved}<p role="status" class="text-xs text-stone-600">Field group saved.</p>{/if}
					</header>
					<form onsubmit={save}>
						<div class="space-y-5 p-5 compact:space-y-4 compact:p-4">
							<div class="grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
								<div class="space-y-1.5">
									<Label for="custom-field-group-name">Group name</Label>
									<Input id="custom-field-group-name" class={control} bind:value={name} placeholder="e.g. Landing page hero" required maxlength={100} />
								</div>
								<div class="space-y-1.5">
									<Label for="custom-field-group-kind">Content type</Label>
									<Select id="custom-field-group-kind" label="Content type" value={kind} items={scopeOptions}
										triggerClass={selectControl} disabled={saving || scopeOptions.length === 1}
										onValueChange={(value) => { kind = value as CustomFieldGroupKind; }} />
								</div>
							</div>

							<div class="space-y-2.5">
								<h3 class="text-[13px] font-semibold text-stone-800">Fields</h3>
								<FieldDefinitions bind:fields={rows} previous={savedGroup?.fields} {groups} groupId={id} {saving} />
							</div>
							{#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
						</div>
						<footer class="flex justify-end border-t border-stone-200 px-5 py-3 compact:px-4 compact:py-2.5">
							<Button type="submit" variant="primary" disabled={saving || !rows.length}>{saving ? 'Saving…' : 'Save group'}</Button>
						</footer>
					</form>
				</Card>
				<MediaPicker />
			{/if}
		</div>
	{:else}
		<p class="text-sm text-stone-600">Ask an owner to manage custom field groups.</p>
	{/if}
</div>
