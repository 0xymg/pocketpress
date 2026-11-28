<script lang="ts">
	import FieldDefinitions from './FieldDefinitions.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import { Textarea } from '$lib/components/ui/textarea/index.js';
	import Checkbox from '$lib/components/ui/checkbox/checkbox.svelte';
	import Select from '$lib/components/ui/select/select.svelte';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { mediaPicker } from '$lib/media-picker-state.svelte';
	import { choiceTypes, customFieldTypes, editorOnlyTypes, nativeInputTypes, nestedTypes, referenceTypes } from '$lib/custom-field-types';
	import type { CustomFieldDefinition, CustomFieldGroup, CustomFieldType } from '$lib/api';

	let { fields = $bindable(), previous = [], groups = [], groupId = '', depth = 0, saving = false }:
		{ fields: CustomFieldDefinition[]; previous?: CustomFieldDefinition[]; groups?: CustomFieldGroup[];
			groupId?: string; depth?: number; saving?: boolean } = $props();
	const id = $props.id();
	const control = 'shadow-none focus-visible:ring-0';
	const selectControl = 'h-[var(--field-height)] w-full px-3 text-[length:var(--control-font-size)] font-normal';
	const booleanDefaults = [{ value: '', label: 'None' }, { value: 'true', label: 'Yes' }, { value: 'false', label: 'No' }];
	const blankField = (): CustomFieldDefinition => ({ key: '', label: '', type: 'text', required: false });
	const blockedDefaults: CustomFieldType[] = ['password', 'gallery', 'wysiwyg', 'checkbox', 'google_map', 'link'];
	const layoutTypes = $derived(customFieldTypes.filter(type => depth < 3 || !nestedTypes.includes(type.value)));

	function changeType(field: CustomFieldDefinition, value: string) {
		field.type = value as CustomFieldType;
		delete field.default;
		delete field.options;
		delete field.min;
		delete field.max;
		delete field.step;
		if (editorOnlyTypes.includes(field.type)) field.required = false;
		field.fields = field.type === 'group' || field.type === 'repeater' ? [blankField()] : undefined;
		field.layouts = field.type === 'flexible_content' ? [{ key: '', label: '', fields: [blankField()] }] : undefined;
	}

	function cloneGroup(field: CustomFieldDefinition, sourceId: string) {
		const source = groups.find(item => item.id === sourceId);
		if (source) field.fields = JSON.parse(JSON.stringify(source.fields));
	}

	function changeDefault(field: CustomFieldDefinition, value: string) {
		if (value === '') {
			delete field.default;
		} else if (field.type === 'boolean') {
			field.default = value === 'true';
		} else if (field.type === 'number' || field.type === 'range') {
			field.default = Number(value);
		} else {
			field.default = value;
		}
	}
</script>

<div class="space-y-2.5">
	{#each fields as field, index}
		{@const saved = previous.find(item => item.key === field.key)}
		{@const prefix = id + '-' + index}
		{@const presentation = editorOnlyTypes.includes(field.type)}
		<section aria-labelledby={prefix + '-title'} class="rounded-md border border-border">
			<header class="flex items-center justify-between gap-2 rounded-t-md border-b border-border bg-muted/40 px-3 py-1.5">
				<h4 id={prefix + '-title'} class="min-w-0 truncate text-[13px] font-medium">{field.label.trim() || 'Untitled field'}</h4>
				{#if !saved}
					<Button size="icon" variant="ghost" title="Remove field" aria-label="Remove field" disabled={saving}
						onclick={() => fields.splice(index, 1)}><Icon name="trash" /></Button>
				{/if}
			</header>
			<div class="space-y-3 p-3">
				<div class="grid gap-3 sm:grid-cols-3">
					<div class="min-w-0 space-y-1.5">
						<Label for={prefix + '-label'}>Label</Label>
						<Input id={prefix + '-label'} class={control} bind:value={field.label} required maxlength={100} />
					</div>
					<div class="min-w-0 space-y-1.5">
						<Label for={prefix + '-key'}>Key</Label>
						<Input id={prefix + '-key'} class={control + ' font-mono'} bind:value={field.key}
							required pattern={'[a-z][a-z0-9_]{0,63}'} readonly={!!saved} />
					</div>
					<div class="min-w-0 space-y-1.5">
						<Label for={prefix + '-type'}>Type</Label>
						<Select id={prefix + '-type'} label="Type" value={field.type} items={layoutTypes} triggerClass={selectControl}
							disabled={!!saved || saving} onValueChange={(value) => changeType(field, value)} />
					</div>
				</div>
				{#if choiceTypes.includes(field.type)}
					<div class="space-y-1.5">
						<Label for={prefix + '-options'}>Options (one per line)</Label>
						<Textarea id={prefix + '-options'} class={control + ' min-h-20'} value={field.options?.join('\n') ?? ''} required
							oninput={(event) => { field.options = event.currentTarget.value.split('\n'); }} />
					</div>
				{/if}
				{#if field.type === 'range'}
					<div class="grid gap-3 sm:grid-cols-3">
						<label class="grid gap-1 text-xs">Minimum <Input type="number" step="any" placeholder="0" bind:value={field.min} /></label>
						<label class="grid gap-1 text-xs">Maximum <Input type="number" step="any" placeholder="100" bind:value={field.max} /></label>
						<label class="grid gap-1 text-xs">Step <Input type="number" step="any" placeholder="1" bind:value={field.step} /></label>
					</div>
				{/if}
				{#if field.type === 'message'}
					<Label for={prefix + '-message'}>Message</Label>
					<Textarea id={prefix + '-message'} maxlength={2000} bind:value={field.instructions} />
				{:else if !presentation}
					{#if field.type === 'boolean'}
						<div class="space-y-1.5 sm:max-w-56">
							<Label for={prefix + '-default'}>Default</Label>
							<Select id={prefix + '-default'} label="Default" value={String(field.default ?? '')} items={booleanDefaults}
								triggerClass={selectControl} onValueChange={(value) => changeDefault(field, value)} />
						</div>
					{:else if field.type === 'media'}
						<div class="flex flex-wrap items-center gap-2">
							<Button size="sm" variant="outline" onclick={async () => {
								const media = await mediaPicker.pick(); if (media) field.default = media.id;
							}}><Icon name="mediaImage" /> {field.default ? 'Replace default image' : 'Choose default image'}</Button>
							{#if field.default}<Button size="sm" variant="ghost" onclick={() => { delete field.default; }}>Clear</Button>{/if}
						</div>
					{:else if !nestedTypes.includes(field.type) && !referenceTypes.includes(field.type) && !blockedDefaults.includes(field.type)}
						<div class="space-y-1.5">
							<Label for={prefix + '-default'}>Default value</Label>
							{#if field.type === 'long_text'}
								<Textarea id={prefix + '-default'} value={String(field.default ?? '')} oninput={(event) => changeDefault(field, event.currentTarget.value)} />
							{:else}
								<Input id={prefix + '-default'} type={nativeInputTypes[field.type] ?? 'text'} step="any"
									value={String(field.default ?? '')} oninput={(event) => changeDefault(field, event.currentTarget.value)} />
							{/if}
						</div>
					{/if}
					<label class="flex min-h-6 cursor-pointer items-center gap-2 text-[13px] text-stone-700"><Checkbox bind:checked={field.required} /> Required to publish</label>
				{/if}
				{#if field.type === 'password'}
					<p class="text-xs text-muted-foreground">Masked text for internal editorial use. Keep account passwords and API keys outside PocketPress.</p>
				{/if}
				{#if field.type === 'clone' && !saved}
					<Label for={prefix + '-clone'}>Copy fields from a group</Label>
					<Select id={prefix + '-clone'} label="Source group" value="" items={groups.filter(item => item.id !== groupId).map(item => ({ value: item.id, label: item.name }))}
						onValueChange={(value) => cloneGroup(field, value)} />
					{#if !field.fields?.length}<p class="text-xs text-muted-foreground">Choose a saved group to copy its field definitions.</p>{/if}
				{/if}
				{#if field.fields}
					<div class="space-y-2 border-l border-border pl-3">
						<p class="text-xs font-medium">Subfields</p>
						<FieldDefinitions bind:fields={field.fields} previous={saved?.fields} {groups} {groupId} depth={depth + 1} {saving} />
					</div>
				{:else if field.layouts}
					<div class="space-y-2 border-l border-border pl-3">
						{#each field.layouts as layout, layoutIndex}
							{@const savedLayout = saved?.layouts?.find(item => item.key === layout.key)}
							<section class="space-y-3 rounded-md border border-border p-3">
								<div class="flex flex-wrap items-end gap-2">
									<label class="grid flex-1 gap-1 text-xs">Layout label <Input bind:value={layout.label} required maxlength={100} /></label>
									<label class="grid flex-1 gap-1 text-xs">Layout key <Input bind:value={layout.key} required readonly={!!savedLayout} pattern={'[a-z][a-z0-9_]{0,63}'} /></label>
									{#if !savedLayout}<Button size="sm" variant="ghost" onclick={() => field.layouts?.splice(layoutIndex, 1)}>Remove layout</Button>{/if}
								</div>
								<FieldDefinitions bind:fields={layout.fields} previous={savedLayout?.fields} {groups} {groupId} depth={depth + 1} {saving} />
							</section>
						{/each}
						<Button size="sm" variant="outline" disabled={saving || field.layouts.length >= 12} onclick={() => field.layouts?.push({ key: '', label: '', fields: [blankField()] })}>
							<Icon name="plus" /> Add layout
						</Button>
					</div>
				{/if}
			</div>
		</section>
	{/each}
	<Button size="sm" variant="outline" onclick={() => fields.push(blankField())} disabled={saving || fields.length >= 32}><Icon name="plus" /> Add field</Button>
</div>
