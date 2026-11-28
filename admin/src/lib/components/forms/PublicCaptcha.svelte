<script lang="ts">
	import { untrack } from 'svelte';
	import { acquireCaptchaWidget, type CaptchaWidgetAPI, type WidgetProvider } from './captcha-widget';

	let { provider, siteKey, onToken, resetKey = 0 }: {
		provider: WidgetProvider; siteKey: string; onToken: (token: string) => void; resetKey?: number;
	} = $props();

	let target: HTMLDivElement;
	let status = $state<'loading' | 'ready' | 'expired' | 'error' | 'unavailable'>('loading');
	let retry = $state(0);

	$effect(() => {
		const name = provider;
		const key = siteKey;
		resetKey;
		retry;
		let active = true;
		let api: CaptchaWidgetAPI | undefined;
		let widgetId: string | undefined;
		const emit = (value: string) => untrack(() => onToken(value));
		emit('');
		status = key ? 'loading' : 'unavailable';
		if (!key) return;

		function invalidate(state: 'expired' | 'error') {
			if (!active) return;
			emit('');
			status = state;
		}

		const resource = acquireCaptchaWidget(name);
		resource.ready.then((loaded) => {
			if (!active) return;
			api = loaded;
			status = 'ready';
			const options = {
				sitekey: key,
				size: target.clientWidth > 0 && target.clientWidth < 305 ? 'compact' : 'normal',
				callback: (token: string) => {
					if (!active) return;
					emit(token);
					status = 'ready';
				},
				'expired-callback': () => invalidate('expired'),
				'error-callback': () => { invalidate('error'); return true; }
			};
			widgetId = api.render(target, name === 'turnstile'
				? { ...options, action: 'form_submit', 'timeout-callback': () => invalidate('expired') }
				: { ...options, 'chalexpired-callback': () => invalidate('expired') });
		}).catch(() => invalidate('error'));

		return () => {
			active = false;
			emit('');
			if (widgetId !== undefined) api?.remove(widgetId);
			resource.release();
		};
	});
</script>

<div class="space-y-2" aria-label="Spam protection">
	<div bind:this={target}></div>
	{#if status === 'loading'}<p role="status" class="text-sm text-muted-foreground">Loading verification…</p>{/if}
	{#if status === 'unavailable'}
		<p role="alert" class="text-sm text-destructive">Verification is currently unavailable.</p>
	{:else if status === 'expired' || status === 'error'}
		<p role="alert" class="text-sm text-destructive">{status === 'expired' ? 'Verification expired.' : 'Verification could not be completed.'}</p>
		<button type="button" class="rounded-sm text-sm font-medium underline underline-offset-4 focus-visible:outline-2" onclick={() => retry++}>Retry verification</button>
	{/if}
</div>
