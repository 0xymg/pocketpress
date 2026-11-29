<script lang="ts">
	import '../app.css';
	import favicon from '$lib/assets/pocketpress-rounded.svg';
	import { goto } from '$app/navigation';
	import { navigating, page } from '$app/state';
	import { auth } from '$lib/auth.svelte';
	import { decideRoute, isHostedForm } from '$lib/route-guard';
	import AppShell from '$lib/components/nav/AppShell.svelte';

	let { children } = $props();

	const pathname = $derived(page.url.pathname);
	const pagePending = $derived(
		!navigating.willUnload && !!navigating.to && navigating.to.url.pathname !== pathname
	);
	const publicForm = $derived(isHostedForm(pathname));
	let bootstrapped = false;

	$effect(() => {
		if (!publicForm && !bootstrapped) {
			bootstrapped = true;
			void auth.init();
		}
	});

	// Guard flow (plan section 9 — first-run setup): while auth state is
	// loading, decideRoute is a no-op and the splash below stays up.
	// Otherwise it redirects between /setup, /login and the app based on
	// initialized/user, mirroring what the server also enforces.
	$effect(() => {
		const target = decideRoute({
			loading: auth.loading,
			initialized: auth.initialized,
			user: auth.user,
			pathname: page.url.pathname
		});
		if (target && target !== page.url.pathname) {
			goto(target, { replaceState: true });
		}
	});

	const isChromeless = $derived(pathname === '/login' || pathname === '/setup' || pathname === '/invite');
</script>

<svelte:head>
	<title>{publicForm ? 'Form' : auth.adminTitle}</title>
	<link rel="icon" href={publicForm ? favicon : auth.branding.logo?.url ?? favicon} />
</svelte:head>

{#if publicForm}
	<div data-sveltekit-reload>{@render children()}</div>
{:else if auth.loading}
	<div class="flex min-h-screen items-center justify-center bg-[var(--theme-bg)]">
		<p class="text-sm text-stone-400">Loading…</p>
	</div>
{:else if isChromeless}
	{@render children()}
{:else if auth.user}
	<AppShell {pathname} {pagePending}>
		{@render children()}
	</AppShell>
{:else}
	<!-- Transient: signed out on an app route while the guard redirects to /login. -->
	<div class="flex min-h-screen items-center justify-center bg-[var(--theme-bg)]">
		<p class="text-sm text-stone-400">Loading…</p>
	</div>
{/if}
