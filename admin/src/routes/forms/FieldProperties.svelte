<script lang="ts">
	import Checkbox from '$lib/components/ui/checkbox/checkbox.svelte';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import Select from '$lib/components/ui/select/select.svelte';
	import { Textarea } from '$lib/components/ui/textarea/index.js';
	import { slugify } from '$lib/slugify';
	import type { FormFieldType, FormStep } from '$lib/public-forms';
	import { fieldTypes, type FieldRow } from './form-designer';

	let { row = $bindable(), index, steps, invalid, onMove }: {
		row: FieldRow; index: number; steps?: FormStep[]; invalid: Record<string,string>;
		onMove: (step: string) => void;
	} = $props();
	const control = 'w-full h-[var(--field-height)] px-3 text-[13px]';
	const types = [...fieldTypes];
	const widths = [{ value: 'full', label: 'Full' }, { value: 'half', label: '1/2' }, { value: 'third', label: '1/3' }] as const;
	const errors = (name: string) => invalid['fields.' + index + '.' + name];
	const id = (name: string) => name + '-' + row.uid;
	function setLabel(value: string) {
		row.field.label = value;
		if (!row.customKey) row.field.key = slugify(value).replaceAll('-', '_').slice(0,64);
	}
</script>

<div class="grid gap-3 rounded-md border border-border bg-muted/25 p-3 sm:grid-cols-2">
	<div class="space-y-1.5"><Label for={id('label')}>Field label</Label><Input id={id('label')} value={row.field.label} maxlength={120} aria-invalid={!!errors('label')} oninput={e => setLabel(e.currentTarget.value)} /></div>
	<div class="space-y-1.5"><Label for={id('key')}>Field key</Label><Input id={id('key')} value={row.field.key} maxlength={64} aria-invalid={!!errors('key')} oninput={e => { row.customKey = true; row.field.key = e.currentTarget.value; }} /></div>
	<div class="space-y-1.5"><Label for={id('type')}>Type</Label><Select id={id('type')} label="Field type" value={row.field.type} items={types} triggerClass={control} invalid={!!errors('type')} onValueChange={value => row.field.type = value as FormFieldType} /></div>
	<label class="flex items-center gap-2 self-end py-2 text-[13px]"><Checkbox bind:checked={row.field.required} /> Required</label>
	{#if row.field.type === 'select' || row.field.type === 'radio'}
		<div class="space-y-1.5 sm:col-span-2"><Label for={id('options')}>Options (one per line)</Label><Textarea id={id('options')} rows={3} aria-invalid={!!errors('options')} bind:value={row.options} /></div>
	{/if}
	{#if !['checkbox','radio','date'].includes(row.field.type)}
		<div class="space-y-1.5"><Label for={id('placeholder')}>Placeholder</Label><Input id={id('placeholder')} maxlength={200} aria-invalid={!!errors('placeholder')} bind:value={row.field.placeholder} /></div>
	{/if}
	<div class="space-y-1.5"><Label for={id('help_text')}>Help text</Label><Input id={id('help_text')} maxlength={500} aria-invalid={!!errors('help_text')} bind:value={row.field.help_text} /></div>
	{#if row.field.type === 'number'}
		{#each ['min','max'] as const as prop}
			<div class="space-y-1.5"><Label for={id(prop)}>{prop === 'min' ? 'Minimum value' : 'Maximum value'}</Label><Input type="number" step="any" id={id(prop)} aria-invalid={!!errors(prop)} bind:value={row.field[prop]} /></div>
		{/each}
	{:else if row.field.type === 'text' || row.field.type === 'textarea'}
		{#each ['min_length','max_length'] as const as prop}
			<div class="space-y-1.5"><Label for={id(prop)}>{prop === 'min_length' ? 'Minimum length' : 'Maximum length'}</Label><Input type="number" min={0} max={row.field.type === 'textarea' ? 5000 : 500} step={1} id={id(prop)} aria-invalid={!!errors(prop)} bind:value={row.field[prop]} /></div>
		{/each}
	{/if}
	<div class="flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-border pt-3 sm:col-span-2">
		<div role="group" aria-label="Field width" class="flex items-center gap-1 text-xs">
			<span class="mr-1 font-medium">Width</span>
			{#each widths as width}
				<button type="button" class="rounded border border-border px-2.5 py-1 hover:bg-muted aria-pressed:border-foreground aria-pressed:bg-foreground aria-pressed:text-background" aria-pressed={(row.field.width || 'full') === width.value} onclick={() => row.field.width = width.value}>{width.label}</button>
			{/each}
		</div>
		<label class="flex items-center gap-2 text-xs"><Checkbox checked={row.field.new_row ?? false} onCheckedChange={checked => row.field.new_row = !!checked} /> Start new row</label>
		{#if steps && steps.length > 1}<div class="ml-auto"><Select label="Move field to step" value={row.field.step_id ?? ''} items={steps.map((step,i) => ({ value:step.id,label:step.title || 'Step ' + (i+1) }))} onValueChange={onMove} /></div>{/if}
	</div>
</div>
