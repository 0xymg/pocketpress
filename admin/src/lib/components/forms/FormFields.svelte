<script lang="ts">
	import { fieldColumnClass, formRows } from '$lib/form-layout';
	import type { FormField } from '$lib/public-forms';
	import Checkbox from '$lib/components/ui/checkbox/checkbox.svelte';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import Select from '$lib/components/ui/select/select.svelte';
	import { Textarea } from '$lib/components/ui/textarea/index.js';

	let { fields, values = $bindable({}), errors = $bindable({}), disabled = false }: {
		fields: FormField[];
		values?: Record<string, string | boolean>;
		errors?: Record<string, string>;
		disabled?: boolean;
	} = $props();
	const prefix = $props.id();
	const rows = $derived(formRows(fields.map((field, index) => ({ field, index })), item => item.field));

	function change(field: FormField, value: string | boolean) {
		values = { ...values, [field.key]: value };
		delete errors['values.' + field.key];
	}
</script>

{#snippet control(field: FormField, index: number)}
	{@const id = prefix + '-' + index}
	{@const key = 'values.' + field.key}
	{@const error = errors[key]}
	{@const describedBy = [field.help_text && id + '-help', error && id + '-error'].filter(Boolean).join(' ') || undefined}
	{@const value = Object.hasOwn(values, field.key) ? values[field.key] : ''}
	<div class="space-y-1.5 break-words">
		{#if field.type === 'checkbox'}
			<label for={id} class="flex items-start gap-2 text-sm">
				<Checkbox {id} class="mt-0.5" checked={value === true} required={field.required} {disabled}
					aria-invalid={!!error} aria-describedby={describedBy}
					onCheckedChange={checked => change(field, checked)} />
				<span>{field.label}{#if field.required}<span aria-hidden="true"> *</span>{/if}</span>
			</label>
		{:else if field.type === 'radio'}
			<div role="radiogroup" class="min-w-0 space-y-2" aria-required={field.required} aria-invalid={!!error}
				aria-labelledby={id + '-label'} aria-describedby={describedBy}>
				<p id={id + '-label'} class="text-[13px] leading-5">{field.label}{#if field.required}<span aria-hidden="true"> *</span>{/if}</p>
				{#each field.options ?? [] as option}
					<label class="flex items-center gap-2 text-sm">
						<input type="radio" name={key} value={option} checked={value === option} required={field.required} {disabled}
							aria-describedby={describedBy} class="size-4 shrink-0 accent-primary" onchange={() => change(field, option)} />
						<span class="min-w-0">{option}</span>
					</label>
				{/each}
			</div>
		{:else}
			<Label for={id} class="text-foreground">{field.label}{#if field.required}<span aria-hidden="true">*</span>{/if}</Label>
			{#if field.type === 'textarea'}
				<Textarea {id} name={key} {disabled} required={field.required} value={String(value)} rows={4} placeholder={field.placeholder}
					aria-invalid={!!error} aria-describedby={describedBy}
					oninput={event => change(field, event.currentTarget.value)} />
			{:else if field.type === 'select'}
				<Select {id} label={field.label} required={field.required} {describedBy}
					items={[{ value: '', label: field.placeholder || 'Choose an option' }, ...(field.options ?? []).map(value => ({ value, label: value }))]}
					value={String(value)} invalid={!!error} {disabled}
					triggerClass="h-[var(--field-height)] w-full text-[13px]" onValueChange={value => change(field, value)} />
			{:else}
				<Input {id} type={field.type} name={key} step={field.type === 'number' ? 'any' : undefined} required={field.required}
					placeholder={field.placeholder} min={field.type === 'date' ? '0001-01-01' : field.min} max={field.type === 'date' ? '9999-12-31' : field.max}
					{disabled} value={String(value)} aria-invalid={!!error} aria-describedby={describedBy}
					oninput={event => change(field, event.currentTarget.value)} />
			{/if}
		{/if}
		{#if field.help_text}<p id={id + '-help'} class="text-xs leading-relaxed text-muted-foreground">{field.help_text}</p>{/if}
		{#if error}<p id={id + '-error'} class="text-xs text-destructive">{error}</p>{/if}
	</div>
{/snippet}

<div class="@container/form-grid space-y-4">
	{#each rows as row}
		<div class="grid grid-cols-1 gap-x-4 gap-y-4 @md/form-grid:grid-cols-12">
			{#each row as item (item.index)}
				<div class={fieldColumnClass(item.field.width)}>
					{@render control(item.field, item.index)}
				</div>
			{/each}
		</div>
	{/each}
</div>
