<script lang="ts">
	import { onMount } from 'svelte';
	import { adminFetch } from '$lib/api';
	import Select from '$lib/components/ui/select/select.svelte';
	import type { WidgetProvider } from './captcha-widget';

	type Choice = WidgetProvider | 'none';
	let { value, onChange, disabled = false }: {
		value: Choice; onChange: (value: Choice) => void; disabled?: boolean;
	} = $props();
	const id = $props.id();
	const providers: { value: WidgetProvider; label: string }[] = [
		{ value: 'turnstile', label: 'Cloudflare Turnstile' },
		{ value: 'hcaptcha', label: 'hCaptcha' }
	];
	let configured = $state<WidgetProvider[]>([]);
	let loading = $state(true);
	let error = $state(false);
	const options = $derived([
		{ value: 'none', label: 'None' },
		...providers.map(option => {
			const available = configured.includes(option.value);
			return { value: option.value, label: !available && !loading && !error ? option.label + ' (unconfigured)' : option.label, disabled: !available };
		})
	]);

	async function load() {
		loading = true;
		error = false;
		try {
			const result = await adminFetch<{ providers: { provider: WidgetProvider; site_key: string }[] }>('/forms/captcha-providers');
			configured = result.providers.map(item => item.provider);
		} catch {
			error = true;
		} finally {
			loading = false;
		}
	}
	onMount(load);
</script>

<div class="grid gap-1.5">
	<label for={id} class="text-xs font-medium text-foreground">Spam protection</label>
	<Select {id} {value} label="Spam protection" items={options} disabled={disabled || loading}
		onValueChange={(choice) => onChange(choice as Choice)} triggerClass="w-full" />
	{#if error}
		<p role="alert" class="text-xs text-destructive">Could not check provider availability.</p>
		<button type="button" class="justify-self-start text-xs underline underline-offset-2" onclick={load}>Retry</button>
	{:else if !loading && configured.length < providers.length}
		<p class="text-xs text-muted-foreground">Unconfigured providers need a site key and secret key on the server.</p>
	{/if}
</div>
