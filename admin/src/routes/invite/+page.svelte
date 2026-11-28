<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { acceptInvitation, ApiError, lookupInvitation, type InvitationDetails } from '$lib/api';
	import { auth } from '$lib/auth.svelte';
	import AdminLogo from '$lib/components/nav/AdminLogo.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';

	let phase = $state<'loading' | 'missing' | 'unavailable' | 'error' | 'ready' | 'accepted'>('loading');
	let invitation = $state<InvitationDetails | null>(null);
	let token = '';
	let request = 0;
	let name = $state('');
	let password = $state('');
	let errors = $state<Record<string, string>>({});
	let message = $state('');
	let submitting = $state(false);

	function isUnavailable(error: unknown): error is ApiError & { code: 'invalid_invitation' | 'email_taken' } {
		return error instanceof ApiError && (error.code === 'invalid_invitation' || error.code === 'email_taken');
	}

	function unavailable(error: ApiError) {
		message = error.code === 'email_taken'
			? 'An account already exists for this email address.'
			: 'This invitation has expired, was revoked, or has already been accepted. Ask a workspace owner for a new link.';
		password = '';
		phase = 'unavailable';
	}

	async function load() {
		const current = ++request;
		const nextToken = new URLSearchParams(window.location.hash.slice(1)).get('token') ?? '';
		if (token !== nextToken) name = password = '';
		token = nextToken;
		message = '';
		errors = {};
		invitation = null;
		phase = token ? 'loading' : 'missing';
		if (!token) return;
		try {
			const result = await lookupInvitation(token);
			if (request !== current) return;
			invitation = result.invitation;
			phase = 'ready';
		} catch (error) {
			if (request !== current) return;
			if (isUnavailable(error)) unavailable(error);
			else phase = 'error';
		}
	}

	onMount(() => {
		void load();
		window.addEventListener('hashchange', load);
		return () => {
			request++;
			window.removeEventListener('hashchange', load);
		};
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (submitting || phase !== 'ready' || !invitation) return;
		const form = event.currentTarget as HTMLFormElement;
		const current = request;
		errors = {};
		message = '';
		if (!name.trim()) errors.name = 'Enter your name.';
		if (Array.from(password).length < 10) errors.password = 'Use at least 10 characters.';
		if (!Object.keys(errors).length) {
			submitting = true;
			try {
				const { user } = await acceptInvitation(token, name.trim(), password);
				auth.user = user;
				auth.initialized = true;
				if (current !== request) return;
				password = token = '';
				phase = 'accepted';
				await goto('/', { replaceState: true });
			} catch (error) {
				if (current !== request || phase === 'accepted') return;
				if (isUnavailable(error)) unavailable(error);
				else if (error instanceof ApiError && error.code === 'validation_failed' && error.details) {
					errors = error.details;
					message = error.message;
				} else message = 'Could not accept the invitation. Try again.';
			} finally {
				submitting = false;
			}
		}
		await tick();
		form.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
	}
</script>

<svelte:head><title>Workspace invitation · {auth.adminTitle}</title></svelte:head>

<main class="grid min-h-dvh place-items-center bg-workspace px-4 py-8">
	<section aria-labelledby="invite-heading" class="w-full max-w-sm space-y-5 rounded-lg border border-border bg-card p-5 sm:p-6">
		<header class="space-y-3">
			<AdminLogo class="h-8 max-w-24" />
			<h1 id="invite-heading" class="text-xl leading-tight font-semibold tracking-tight">
				{phase === 'accepted' ? 'Invitation accepted' : phase === 'unavailable' || phase === 'missing' ? 'Invitation unavailable' : `Join ${auth.adminTitle}`}
			</h1>
		</header>

		{#if phase === 'loading'}
			<p role="status" class="text-sm text-muted-foreground">Checking invitation…</p>
		{:else if phase === 'missing' || phase === 'unavailable'}
			<p role="alert" class="text-sm text-muted-foreground">
				{phase === 'missing' ? 'Open the full invitation link from your workspace owner.' : message}
			</p>
			<Button variant="outline" size="sm" href={auth.user ? '/' : '/login'}>{auth.user ? 'Return to workspace' : 'Go to sign in'}</Button>
		{:else if phase === 'error'}
			<p role="alert" class="text-sm text-destructive">Could not check this invitation. Try again.</p>
			<Button variant="outline" size="sm" onclick={load}>Retry</Button>
		{:else if phase === 'accepted'}
			<Button variant="primary" href="/">Open workspace</Button>
		{:else if invitation}
			<form onsubmit={submit} novalidate>
				<fieldset disabled={submitting} class="min-w-0 space-y-4">
					<dl class="space-y-2 border-y border-border py-3 text-[13px]">
						<div class="flex items-baseline justify-between gap-3">
							<dt class="text-muted-foreground">Email</dt><dd class="min-w-0 break-all text-right">{invitation.email}</dd>
						</div>
						<div class="flex items-baseline justify-between gap-3">
							<dt class="text-muted-foreground">Role</dt><dd>{invitation.role === 'owner' ? 'Owner' : 'Editor'}</dd>
						</div>
					</dl>
					<div class="space-y-1.5">
						<Label for="invite-name">Your name</Label>
						<Input id="invite-name" name="name" autocomplete="name" bind:value={name} required
							aria-invalid={!!errors.name} aria-describedby={errors.name ? 'invite-name-error' : undefined} />
						{#if errors.name}<p id="invite-name-error" class="text-xs text-destructive">{errors.name}</p>{/if}
					</div>
					<div class="space-y-1.5">
						<Label for="invite-password">Password</Label>
						<Input id="invite-password" type="password" name="password" autocomplete="new-password" bind:value={password} required
							aria-invalid={!!errors.password} aria-describedby={errors.password ? 'invite-password-error' : 'invite-password-help'} />
						{#if errors.password}<p id="invite-password-error" class="text-xs text-destructive">{errors.password}</p>
						{:else}<p id="invite-password-help" class="text-xs text-muted-foreground">At least 10 characters.</p>{/if}
					</div>
					{#if auth.user}
						<p class="break-words text-[13px] text-muted-foreground">Signed in as <strong>{auth.user.email}</strong>. Accepting switches this browser to {invitation.email}.</p>
					{/if}
					{#if message}<p role="alert" class="text-sm text-destructive">{message}</p>{/if}
					<Button type="submit" variant="primary" class="w-full" disabled={submitting}>
						{submitting ? 'Accepting…' : auth.user ? 'Accept and switch account' : 'Accept invitation'}
					</Button>
					{#if auth.user && !submitting}
						<a href="/" class="block text-center text-xs font-medium underline underline-offset-2">Keep current account</a>
					{/if}
				</fieldset>
			</form>
		{/if}
	</section>
</main>
