<script lang="ts">
	import { tick, type Snippet } from 'svelte';
	import Sidebar from './Sidebar.svelte';
	import AdminLogo from './AdminLogo.svelte';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import AccountMenu from './AccountMenu.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { auth } from '$lib/auth.svelte';

	let {
		pathname,
		pagePending = false,
		children
	}: { pathname: string; pagePending?: boolean; children: Snippet } = $props();

	let drawerOpen = $state(false);
	let showProgress = $state(false);
	let pageContent = $state<HTMLDivElement>();
	let previousPath: string | undefined;
	let navigationButton: HTMLButtonElement;
	let drawer: HTMLElement;
	const createLinks = {
		forms: { href: '/forms/new', label: 'Create a form' },
		pages: { href: '/pages/new', label: 'Create a page' },
		posts: { href: '/posts/new', label: 'Create a post' }
	};
	const section = $derived(pathname.split('/')[1]);
	const createLink = $derived(createLinks[section === 'forms' || section === 'pages' ? section : 'posts']);

	$effect(() => {
		if (!pagePending) {
			showProgress = false;
			return;
		}
		const timer = setTimeout(() => (showProgress = true), 120);
		return () => clearTimeout(timer);
	});

	$effect(() => {
		const path = pathname;
		const element = pageContent;
		if (!element) return;
		const enteredPage = previousPath !== undefined && previousPath !== path;
		previousPath = path;
		if (!enteredPage || window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return;
		const animation = element.animate?.(
			[{ opacity: 0.72 }, { opacity: 1 }],
			{ duration: 160, easing: 'ease-out' }
		);
		return () => animation?.cancel();
	});

	function closeDrawer(restoreFocus = false) {
		drawerOpen = false;
		if (restoreFocus) navigationButton?.focus();
	}

	async function toggleDrawer() {
		if (drawerOpen) {
			closeDrawer(true);
			return;
		}
		drawerOpen = true;
		await tick();
		(drawer.querySelector<HTMLAnchorElement>('a[aria-current="page"]') ?? drawer.querySelector('a'))?.focus();
	}

</script>

<svelte:window onkeydown={(event) => { if (event.key === 'Escape' && drawerOpen) closeDrawer(true); }} />

<div class="min-h-dvh bg-chrome text-foreground">
	<header class="sticky top-0 z-40 flex h-[var(--app-header-height)] items-center justify-between gap-2 border-b border-border bg-chrome px-3 sm:gap-4 sm:px-4 md:border-b-0 md:pr-[var(--workspace-inset)]">
		<div class="flex min-w-0 items-center gap-1.5">
			<button
				bind:this={navigationButton}
				type="button"
				aria-label="Open navigation"
				aria-expanded={drawerOpen}
				aria-controls="admin-drawer"
				class="grid size-8 shrink-0 place-items-center rounded-md text-stone-700 hover:bg-accent hover:text-primary md:hidden"
				onclick={toggleDrawer}
			>
				<Icon name="menu" class="size-5" />
			</button>

			<a href="/" class="flex min-w-0 items-center gap-2.5 rounded-md px-1.5 py-1.5 text-[14px] font-semibold tracking-tight hover:bg-control-hover" onclick={() => closeDrawer()}>
				<AdminLogo class="h-6 max-w-14 rounded-sm sm:max-w-24" />
				<span class="truncate">{auth.adminTitle}</span>
			</a>
		</div>

		<div class="flex shrink-0 items-center gap-2 sm:gap-3">
			<Button href={createLink.href} aria-label={createLink.label} title={createLink.label} size="sm" variant="outline" class="shrink-0 max-sm:px-2" onclick={() => closeDrawer()}>
				<Icon name="plus" />
				<span class="hidden sm:inline">New</span>
			</Button>
			{#if auth.user}
				<AccountMenu user={auth.user} />
			{/if}
		</div>
		{#if showProgress}
			<div class="route-progress pointer-events-none absolute inset-x-0 bottom-0 h-0.5 overflow-hidden bg-primary/15"
				role="progressbar" aria-label="Loading page"></div>
		{/if}
	</header>

	<div class="flex items-start">
		<aside class="sticky top-[var(--app-header-height)] hidden h-[calc(100dvh-var(--app-header-height))] w-[var(--nav-width)] shrink-0 md:flex">
			<Sidebar {pathname} />
		</aside>

		<main aria-busy={pagePending} class="min-h-[calc(100dvh-var(--app-header-height))] min-w-0 flex-1 bg-workspace px-4 pt-6 pb-12 sm:px-6 md:mr-[var(--workspace-inset)] md:mb-[var(--workspace-inset)] md:min-h-[calc(100dvh-var(--app-header-height)-var(--workspace-inset))] md:rounded-lg md:border md:border-border xl:px-9 xl:pt-8 compact:pt-4 compact:pb-8 compact:sm:px-5 compact:xl:px-7 compact:xl:pt-5">
			<div bind:this={pageContent}>{@render children()}</div>
		</main>
	</div>

	{#if drawerOpen}
		<button type="button" aria-label="Close navigation" class="fixed inset-0 top-[var(--app-header-height)] z-40 bg-[var(--theme-overlay)] md:hidden" onclick={() => closeDrawer(true)}></button>
	{/if}
	<aside bind:this={drawer} id="admin-drawer" hidden={!drawerOpen} class="fixed inset-y-0 top-[var(--app-header-height)] left-0 z-50 w-60 border-r border-border bg-chrome md:hidden">
		{#if drawerOpen}<Sidebar {pathname} onNavigate={() => closeDrawer()} />{/if}
	</aside>
</div>

<style>
	.route-progress::before {
		content: '';
		display: block;
		width: 36%;
		height: 100%;
		background: var(--primary);
		animation: route-loading 850ms ease-in-out infinite;
	}

	@keyframes route-loading {
		from { transform: translateX(-100%); }
		to { transform: translateX(280%); }
	}

	@media (prefers-reduced-motion: reduce) {
		.route-progress::before { animation: none; }
	}
</style>
