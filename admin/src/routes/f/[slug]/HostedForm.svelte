<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { ApiError } from '$lib/api';
	import { loadPublicForm, submitPublicForm, type FormDefinition, type FormValues } from '$lib/public-forms';
	import FormRunner from '$lib/components/forms/FormRunner.svelte';
	import PublicCaptcha from '$lib/components/forms/PublicCaptcha.svelte';
	import { Button } from '$lib/components/ui/button/index.js';

	let { slug }: { slug: string } = $props();
	let definition = $state<FormDefinition | null>(null);
	let phase = $state<'loading' | 'error' | 'unavailable' | 'ready' | 'sent'>('loading');
	let answers = $state<Record<string, string | boolean>>({});
	let website = $state('');
	let captchaToken = $state('');
	let captchaReset = $state(0);
	let successHeading = $state<HTMLHeadingElement>();
	const lifetime = new AbortController();

	async function load() {
		phase = 'loading';
		captchaToken = '';
		try {
			const form = await loadPublicForm(slug, lifetime.signal);
			if (lifetime.signal.aborted) return;
			const previous = answers;
			answers = Object.fromEntries(form.fields.map(field => {
				const value = Object.hasOwn(previous, field.key) ? previous[field.key] : undefined;
				if (field.type === 'checkbox') return [field.key, value === true];
				if ((field.type === 'select' || field.type === 'radio') && !field.options?.includes(String(value))) return [field.key, ''];
				return [field.key, typeof value === 'string' ? value : ''];
			}));
			definition = form;
			phase = 'ready';
		} catch (error) {
			if (lifetime.signal.aborted) return;
			phase = error instanceof ApiError && error.status === 404 ? 'unavailable' : 'error';
		}
	}

	onMount(() => {
		void load();
		return () => lifetime.abort();
	});

	async function send(values: FormValues) {
		if (!definition) return;
		const provider = definition.captcha_provider;
		try {
			await submitPublicForm(slug, values, website, provider ? captchaToken : undefined);
			if (lifetime.signal.aborted) return;
			answers = {};
			website = '';
			phase = 'sent';
			await tick();
			successHeading?.focus();
		} catch (error) {
			if (lifetime.signal.aborted) return;
			if (error instanceof ApiError && error.status === 404) {
				phase = 'unavailable';
				return;
			}
			if (provider) {
				captchaToken = '';
				captchaReset++;
			}
			throw error;
		}
	}
</script>

<svelte:head><title>{definition?.name ?? 'Form'}</title></svelte:head>

<main class="mx-auto w-full max-w-xl px-4 py-6 text-foreground sm:px-6 sm:py-8">
	{#if phase === 'loading'}
		<p role="status" class="text-sm text-muted-foreground">Loading form…</p>
	{:else if phase === 'unavailable'}
		<h1 class="text-xl font-semibold tracking-tight">Form unavailable</h1>
		<p class="mt-2 text-sm text-muted-foreground">This form is no longer accepting submissions.</p>
	{:else if phase === 'error'}
		<p role="alert" class="text-sm text-destructive">Could not load the form.</p>
		<Button variant="outline" size="sm" class="mt-3" onclick={load}>Retry</Button>
	{:else if phase === 'sent' && definition}
		<h1 bind:this={successHeading} tabindex="-1" class="text-xl font-semibold tracking-tight outline-none">{definition.name}</h1>
		<p role="status" class="mt-3 whitespace-pre-line text-sm">{definition.success_message || 'Your response has been received.'}</p>
	{:else if definition}
		<h1 id="form-title" class="mb-5 break-words text-2xl font-semibold tracking-tight">{definition.name}</h1>
		<FormRunner {definition} bind:answers onSubmit={send} onReload={load} finalDisabled={!!definition.captcha_provider && !captchaToken}>
			{#snippet finalFields()}
				<div aria-hidden="true" class="absolute size-px overflow-hidden [clip-path:inset(100%)]">
					<label for="form-honeypot">Leave this field empty</label>
					<input id="form-honeypot" type="text" name="website" autocomplete="off" tabindex="-1" bind:value={website} />
				</div>
				{#if definition?.captcha_provider}
					<PublicCaptcha provider={definition.captcha_provider} siteKey={definition.captcha_site_key ?? ''}
						onToken={token => { captchaToken = token; }} resetKey={captchaReset} />
				{/if}
			{/snippet}
		</FormRunner>
	{/if}
</main>
