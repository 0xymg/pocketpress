<script lang="ts">
	import CustomFieldControls from './CustomFieldControls.svelte';
	import CustomFieldReference from './CustomFieldReference.svelte';
	import LexicalEditor from './LexicalEditor.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { mediaPicker } from '$lib/media-picker-state.svelte';
	import Select from '$lib/components/ui/select/select.svelte';
	import Checkbox from '$lib/components/ui/checkbox/checkbox.svelte';
	import { nativeInputTypes, referenceTypes } from '$lib/custom-field-types';
	import type { CustomFieldDefinition, CustomFieldValue } from '$lib/api';

	type Values = Record<string, CustomFieldValue>;
	let { fields, values, errors, change, path = 'custom_fields.', label = 'Custom fields' }: {
		fields: CustomFieldDefinition[]; values: Values; errors: Record<string, string>;
		change: (key: string, value: CustomFieldValue) => void; path?: string; label?: string;
	} = $props();
	const id = $props.id();
	const inputClass = 'w-full rounded-md border border-stone-200 bg-card px-3 py-2 text-[13px] outline-none focus-visible:border-primary';
	const boolOptions = [{ value: 'true', label: 'Yes' }, { value: 'false', label: 'No' }];
	const emptyOption = { value: '', label: 'Choose…' };
	const icons = ['archive', 'check', 'folder', 'form', 'grid', 'journal', 'link', 'mediaImage', 'page', 'palette', 'plus', 'settings', 'shieldCheck'];

	function object(value?: CustomFieldValue): Values {
		return value && typeof value === 'object' && !Array.isArray(value) ? value : {};
	}
	function list(value?: CustomFieldValue): CustomFieldValue[] {
		return Array.isArray(value) ? value : [];
	}
	const text = (value?: CustomFieldValue) => typeof value === 'string' ? value : '';

	let activeTab = $state('');
	const sections = $derived.by(() => {
		const sections: { marker?: CustomFieldDefinition; items: CustomFieldDefinition[] }[] = [{ items: [] }];
		for (const field of fields) {
			if (field.type === 'tab' || field.type === 'accordion') sections.push({ marker: field, items: [] });
			else sections[sections.length - 1].items.push(field);
		}
		return sections;
	});
	const tabs = $derived(sections.flatMap(section => section.marker?.type === 'tab' ? [section.marker] : []));
	const visibleTab = $derived(tabs.some(tab => tab.key === activeTab) ? activeTab : tabs[0]?.key);

	function rowMove(rows: CustomFieldValue[], index: number, direction: number) {
		const copy = [...rows];
		const [row] = copy.splice(index, 1);
		copy.splice(index + direction, 0, row);
		return copy;
	}

	function numberOrNull(input: HTMLInputElement) {
		return Number.isFinite(input.valueAsNumber) ? input.valueAsNumber : null;
	}
</script>

{#snippet controls(items: CustomFieldDefinition[])}
	{#each items as field (field.key)}
		{@const key = field.key}
		{@const controlId = id + '-' + key}
		{@const value = Object.hasOwn(values, key) ? values[key] : field.default}
		{@const property = path + key}
		{@const error = errors[property]}
		{@const changeValue = (value: CustomFieldValue) => change(key, value)}
		{#if field.type === 'message'}
			<div class="rounded-md border border-border bg-muted/40 p-3 text-sm">
				<strong>{field.label}</strong>
				{#if field.instructions}<p class="mt-1 whitespace-pre-wrap text-muted-foreground">{field.instructions}</p>{/if}
			</div>
		{:else}
			<div class="space-y-1.5">
				<label for={controlId} data-field-key={key} class="block text-[13px] font-medium">
					{field.label}{field.required ? ' *' : ''}
				</label>
				{#if field.type === 'long_text'}
					<textarea id={controlId} class={inputClass} rows="3" value={text(value)} aria-invalid={!!error}
						oninput={event => changeValue(event.currentTarget.value || null)}></textarea>
				{:else if field.type === 'select' || field.type === 'boolean' || field.type === 'icon_picker'}
					<Select id={controlId} label={field.label} triggerClass="w-full" invalid={!!error}
						value={String(value ?? '')} items={[emptyOption, ...(field.type === 'boolean' ? boolOptions :
							(field.type === 'icon_picker' ? icons : field.options ?? []).map(item => ({ value: item, label: item })))]}
						onValueChange={entry => changeValue(entry === '' ? null : field.type === 'boolean' ? entry === 'true' : entry)} />
				{:else if field.type === 'radio' || field.type === 'button_group'}
					<div id={controlId} role="radiogroup" aria-label={field.label} class={field.type === 'button_group' ? 'flex flex-wrap gap-1' : 'grid gap-1.5'}>
						{#each field.options ?? [] as option (option)}
							<label class={field.type === 'button_group' ? 'rounded-md border border-border px-3 py-1.5 text-xs has-checked:bg-accent' : 'flex items-center gap-2 text-sm'}>
								<input type="radio" name={controlId} class={field.type === 'button_group' ? 'sr-only' : 'accent-primary'} checked={value === option}
									onchange={() => changeValue(option)} />{option}
							</label>
						{/each}
					</div>
				{:else if field.type === 'checkbox'}
					<div id={controlId} role="group" aria-label={field.label} class="grid gap-1.5">
						{#each field.options ?? [] as option (option)}
							<label class="flex items-center gap-2 text-sm"><Checkbox checked={list(value).includes(option)}
								onCheckedChange={checked => changeValue(checked ? [...list(value), option] : list(value).filter(item => item !== option))} />{option}</label>
						{/each}
					</div>
				{:else if field.type === 'media' || field.type === 'gallery'}
					{@const images = list(value).filter(item => typeof item === 'string')}
					{#if field.type === 'gallery'}
						<div class="flex flex-wrap gap-2">
							{#each images as asset, index (asset)}
								<div class="rounded-md border border-border p-1">
									<img class="size-20 rounded object-cover" src={'/api/files/' + encodeURIComponent(asset) + '/image'} alt="" loading="lazy" />
									<div class="flex justify-center">
										<Button variant="ghost" size="sm" aria-label="Move image earlier" disabled={index === 0} onclick={() => changeValue(rowMove(images, index, -1))}>↑</Button>
										<Button variant="ghost" size="sm" aria-label="Move image later" disabled={index === images.length - 1} onclick={() => changeValue(rowMove(images, index, 1))}>↓</Button>
										<Button variant="ghost" size="sm" aria-label="Remove image" onclick={() => changeValue(images.filter(item => item !== asset))}>×</Button>
									</div>
								</div>
							{/each}
						</div>
					{/if}
					<div class="flex items-center gap-2">
						<Button id={controlId} variant="outline" size="sm" disabled={images.length >= 50} onclick={async () => {
							const media = await mediaPicker.pick();
							if (!media) return;
							if (field.type === 'media') changeValue(media.id);
							else if (!images.includes(media.id)) changeValue([...images, media.id]);
						}}>{field.type === 'gallery' ? 'Add image' : value ? 'Replace image' : 'Choose image'}</Button>
						{#if field.type === 'media' && value}<Button variant="ghost" size="sm" onclick={() => changeValue(null)}>Clear</Button>{/if}
					</div>
				{:else if referenceTypes.includes(field.type)}
					<CustomFieldReference id={controlId} label={field.label} type={field.type} {value} change={changeValue} />
				{:else if field.type === 'wysiwyg'}
					<div id={controlId} class="rounded-md border border-border">
						<LexicalEditor initialJson={text(object(value).json)} compactField ariaLabel={field.label}
							onChange={(json, html) => changeValue({json, html})} onInsertImage={async () => {
								const image = await mediaPicker.pick();
								return image ? {src: image.url, alt: image.alt} : null;
							}} />
					</div>
				{:else if field.type === 'range'}
					{@const min = field.min ?? 0}
					{@const max = field.max ?? 100}
					<div class="flex items-center gap-2">
						<input type="range" id={controlId} min={min} max={max} step={field.step ?? 1}
							value={typeof value === 'number' ? value : min} class="min-w-16 grow accent-primary"
							oninput={event => changeValue(event.currentTarget.valueAsNumber)} />
						<output for={controlId} class="text-sm tabular-nums">{typeof value === 'number' ? value : '—'}</output>
						<Button variant="ghost" size="sm" onclick={() => changeValue(typeof value === 'number' ? null : min)}>{typeof value === 'number' ? 'Clear' : 'Set value'}</Button>
					</div>
				{:else if field.type === 'color_picker'}
					<div class="flex items-center gap-2">
						<input type="color" id={controlId} value={text(value) || '#000000'} onchange={event => changeValue(event.currentTarget.value)} />
						<Button variant="ghost" size="sm" onclick={() => changeValue(value ? null : '#000000')}>{value ? 'Clear' : 'Set color'}</Button>
					</div>
				{:else if field.type === 'link' || field.type === 'google_map'}
					{@const details = object(value)}
					<div role="group" id={controlId} aria-label={field.label} class="grid gap-2 rounded-md border border-border p-2 sm:grid-cols-2">
						{#if field.type === 'link'}
							<label class="grid gap-1 text-xs">URL <input type="url" class={inputClass} value={text(details.url)} oninput={event => changeValue({...details, url: event.currentTarget.value})} /></label>
							<label class="grid gap-1 text-xs">Link title <input class={inputClass} value={text(details.title)} oninput={event => changeValue({...details, title: event.currentTarget.value})} /></label>
							<label class="flex items-center gap-2 text-xs"><Checkbox checked={details.new_tab === true} onCheckedChange={checked => changeValue({...details, new_tab: checked})} /> Open in new tab</label>
						{:else}
							<label class="grid gap-1 text-xs">Latitude <input type="number" min="-90" max="90" step="any" class={inputClass} value={details.lat ?? ''} oninput={event => changeValue({...details, lat: numberOrNull(event.currentTarget)})} /></label>
							<label class="grid gap-1 text-xs">Longitude <input type="number" min="-180" max="180" step="any" class={inputClass} value={details.lng ?? ''} oninput={event => changeValue({...details, lng: numberOrNull(event.currentTarget)})} /></label>
							<label class="grid gap-1 text-xs sm:col-span-2">Address <input class={inputClass} value={text(details.address)} oninput={event => changeValue({...details, address: event.currentTarget.value})} /></label>
						{/if}
						{#if value}<Button variant="ghost" size="sm" onclick={() => changeValue(null)}>Clear</Button>{/if}
					</div>
				{:else if field.type === 'group' || field.type === 'clone'}
					{@const nested = object(value)}
					<div id={controlId} class="space-y-2 border-l border-border pl-3">
						<CustomFieldControls fields={field.fields ?? []} values={nested} {errors} path={property + '.'} label={field.label}
							change={(key, value) => changeValue({...nested, [key]: value})} />
					</div>
				{:else if field.type === 'repeater' || field.type === 'flexible_content'}
					{@const rows = list(value)}
					<div id={controlId} class="space-y-2">
						{#each rows as row, index}
							{@const cells = object(row)}
							{@const layout = field.layouts?.find(item => item.key === cells.acf_fc_layout)}
							<section class="space-y-3 rounded-md border border-border p-3">
								<header class="flex items-center justify-between gap-2">
									<h3 class="text-xs font-medium">{layout?.label ?? 'Row'} {index + 1}</h3>
									<div class="flex gap-1">
										<Button variant="ghost" size="sm" aria-label="Move row up" disabled={index === 0} onclick={() => changeValue(rowMove(rows, index, -1))}>↑</Button>
										<Button variant="ghost" size="sm" aria-label="Move row down" disabled={index === rows.length - 1} onclick={() => changeValue(rowMove(rows, index, 1))}>↓</Button>
										<Button variant="ghost" size="sm" onclick={() => changeValue(rows.filter((_, i) => i !== index))}>Remove row</Button>
									</div>
								</header>
								{#key layout?.key}
									<CustomFieldControls fields={layout?.fields ?? field.fields ?? []} values={cells} {errors} path={property + '.'} label={layout?.label ?? field.label}
										change={(key, value) => changeValue(rows.map((cell, i) => i === index ? {...cells, [key]: value} : cell))} />
								{/key}
							</section>
						{/each}
						{#if field.type === 'repeater'}
							<Button variant="outline" size="sm" disabled={rows.length >= 50} onclick={() => changeValue([...rows, {}])}>Add row</Button>
						{:else}
							<Select label="Add layout" value="" items={(field.layouts ?? []).map(item => ({value: item.key, label: item.label}))} disabled={rows.length >= 50}
								onValueChange={layout => { if (layout) changeValue([...rows, {acf_fc_layout: layout}]); }} />
						{/if}
					</div>
				{:else}
					<input id={controlId} class={inputClass} type={nativeInputTypes[field.type] ?? 'text'}
						spellcheck={field.type === 'password' ? false : undefined} autocomplete={field.type === 'password' ? 'off' : undefined}
						step={field.type === 'number' ? 'any' : undefined} value={String(value ?? '')} aria-invalid={!!error}
						oninput={event => changeValue(field.type === 'number' ? numberOrNull(event.currentTarget) : event.currentTarget.value || null)} />
				{/if}
				{#if error}<p class="text-xs text-destructive">{error}</p>{/if}
			</div>
		{/if}
	{/each}
{/snippet}

{#if tabs.length}
	<div class="flex flex-wrap gap-1 border-b border-border pb-2" role="group" aria-label={label + ' tabs'}>
		{#each tabs as tab (tab.key)}
			<Button variant={visibleTab === tab.key ? 'outline' : 'ghost'} size="sm" aria-pressed={visibleTab === tab.key}
				onclick={() => activeTab = tab.key}>{tab.label}</Button>
		{/each}
	</div>
{/if}
{#each sections as section (section.marker?.key ?? '')}
	{#if section.marker?.type === 'accordion'}
		<details class="space-y-2 rounded-md border border-border p-2" open>
			<summary class="cursor-pointer text-sm font-medium">{section.marker.label}</summary>
			{@render controls(section.items)}
		</details>
	{:else}
		<div class="space-y-3" hidden={section.marker?.type === 'tab' && visibleTab !== section.marker.key}>
			{@render controls(section.items)}
		</div>
	{/if}
{/each}
