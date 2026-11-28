<script lang="ts">
	import { tick, type Snippet } from 'svelte';
	import { ApiError } from '$lib/api';
	import type { FormDefinition, FormValues } from '$lib/public-forms';
	import { Button } from '$lib/components/ui/button/index.js';
	import FormFields from './FormFields.svelte';
	import { formSteps, validateAnswers, type Answers } from './form-runner';

	let { definition, answers = $bindable({}), onSubmit, onReload, finalFields, finalDisabled = false }: {
		definition: FormDefinition;
		answers?: Answers;
		onSubmit: (values: FormValues) => void | Promise<void>;
		onReload?: () => void;
		finalFields?: Snippet;
		finalDisabled?: boolean;
	} = $props();
	const steps = $derived(formSteps(definition));
	let step = $state(0);
	const current = $derived(steps[step]);
	const last = $derived(step === steps.length - 1);
	let errors = $state<Record<string, string>>({});
	let message = $state('');
	let reloadAvailable = $state(false);
	let busy = $state(false);
	let heading = $state<HTMLHeadingElement>();
	let form = $state<HTMLFormElement>();

	async function navigate(index: number) {
		message = '';
		reloadAvailable = false;
		step = index;
		await tick();
		heading?.focus();
	}

	function focusError() {
		const invalid = form?.querySelector<HTMLElement>('[aria-invalid="true"]');
		if (invalid?.getAttribute('role') === 'radiogroup') invalid.querySelector('input')?.focus();
		else invalid?.focus();
	}

	async function showErrors(fields: Record<string, string>) {
		errors = fields;
		const first = steps.findIndex(group => group.fields.some(field => fields['values.' + field.key]));
		if (first >= 0) step = first;
		await tick();
		focusError();
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy || !current) return;
		message = '';
		reloadAvailable = false;
		const fields = last ? definition.fields : current.fields;
		const checked = validateAnswers(fields, answers, form);
		const issues = { ...errors, ...checked.errors };
		if (fields.some(field => issues['values.' + field.key])) {
			await showErrors(issues);
			return;
		}
		if (!last) {
			await navigate(step + 1);
			return;
		}
		errors = {};
		if (finalDisabled) return;
		busy = true;
		try {
			await onSubmit(checked.values);
		} catch (error) {
			busy = false;
			if (error instanceof ApiError && error.code === 'validation_failed') {
				const details = error.details ?? {};
				message = details.captcha_token ?? 'Review the fields below. If the form has changed, reload it.';
				reloadAvailable = !details.captcha_token;
				if (!details.captcha_token) await showErrors(details);
			} else if (error instanceof ApiError && error.code === 'form_changed') {
				message = 'This form has changed. Reload it before submitting.';
				reloadAvailable = true;
			} else if (error instanceof ApiError && error.code === 'captcha_unavailable') {
				message = 'Verification is temporarily unavailable. Please try again later.';
			} else if (error instanceof ApiError && error.status === 429) {
				message = 'Too many submissions. Please wait before trying again.';
			} else message = 'Could not confirm your submission. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}
</script>

<form bind:this={form} aria-label={definition.name || 'Form'} novalidate onsubmit={submit}>
	<fieldset class="min-w-0 space-y-4" disabled={busy}>
		{#if definition.steps?.length}
			<div class="space-y-1.5">
				{#if steps.length > 1}
					<p class="text-xs text-muted-foreground" aria-live="polite">Step {step + 1} of {steps.length}</p>
					<progress aria-label="Form progress" value={step + 1} max={steps.length} class="block h-1 w-full overflow-hidden rounded-full bg-muted accent-primary"></progress>
				{/if}
				<h2 bind:this={heading} tabindex="-1" class="text-base font-semibold outline-none">{current.title || 'Untitled step'}</h2>
				{#if current.description}<p class="whitespace-pre-line text-sm text-muted-foreground">{current.description}</p>{/if}
			</div>
		{/if}
		{#key step}
			<FormFields fields={current.fields} bind:values={answers} bind:errors disabled={busy} />
		{/key}
		{#if last && finalFields}{@render finalFields()}{/if}
		{#if message}
			<p role="alert" class="text-sm text-destructive">{message}</p>
			{#if reloadAvailable && onReload}<Button variant="outline" size="sm" onclick={onReload}>Reload form</Button>{/if}
		{/if}
		<div class="flex flex-wrap items-center gap-2">
			{#if step > 0}<Button variant="outline" disabled={busy} onclick={() => navigate(step - 1)}>Back</Button>{/if}
			<Button type="submit" variant="primary" disabled={busy || (last && finalDisabled)}>
				{busy ? 'Submitting…' : last ? definition.submit_label || 'Submit' : 'Next'}
			</Button>
		</div>
	</fieldset>
</form>
