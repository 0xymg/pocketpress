<script lang="ts">
	import { onMount } from 'svelte';
	import { DropdownMenu } from 'bits-ui';
	import { goto } from '$app/navigation';
	import type { User } from '$lib/api';
	import { auth } from '$lib/auth.svelte';
	import Icon from '$lib/components/ui/icon/Icon.svelte';

	let { user }: { user: User } = $props();
	const identityId = $props.id();
	const initials = $derived.by(() => {
		const names = user.name.trim().split(/\s+/);
		const first = Array.from(names[0])[0] ?? '?';
		const last = names.length > 1 ? Array.from(names[names.length - 1])[0] : '';
		return (first + last).toLocaleUpperCase();
	});
	const itemClass = 'flex min-h-8 w-full cursor-default items-center gap-2 rounded-sm px-2 text-[13px] text-foreground outline-none data-[highlighted]:bg-accent data-[highlighted]:text-accent-foreground';
	const panelClass = 'z-60 max-h-[var(--bits-dropdown-menu-content-available-height)] overflow-y-auto rounded-md border border-stone-200 bg-popover p-1 text-popover-foreground shadow-md';
	let loggingOut = $state(false);
	let logoutError = $state('');
	async function logout() {
		if (loggingOut) return;
		loggingOut = true;
		logoutError = '';
		try {
			await auth.logout();
			await goto('/login');
		} catch {
			logoutError = 'Could not sign out. Please try again.';
		} finally {
			loggingOut = false;
		}
	}

	const themeKey = 'pp:admin:theme';
	const densityKey = 'pp:admin:density';
	const modeKey = 'pp:admin:mode';
	const systemMode = '(prefers-color-scheme: dark)';
	const modes = [
		{ value: 'system', label: 'System' },
		{ value: 'light', label: 'Light' },
		{ value: 'dark', label: 'Dark' }
	];
	const themes = [
		{ value: 'monochrome', label: 'Black & white' },
		{ value: 'violet', label: 'Violet' },
		{ value: 'ocean', label: 'Ocean' },
		{ value: 'forest', label: 'Forest' },
		{ value: 'sand', label: 'Sand' },
		{ value: 'rose', label: 'Rose' }
	];
	const densities = [
		{ value: 'comfort', label: 'Comfort' },
		{ value: 'compact', label: 'Compact' }
	];
	let theme = $state('monochrome');
	let density = $state('comfort');
	let mode = $state('dark');
	let dark = $state(true);

	function applyTheme(value: string | null) {
		theme = themes.find((item) => item.value === value)?.value ?? 'monochrome';
		document.documentElement.dataset.adminTheme = theme;
	}

	function applyDensity(value: string | null) {
		density = value === 'compact' ? 'compact' : 'comfort';
		document.documentElement.dataset.adminDensity = density;
	}

	function applyMode(value: string | null) {
		mode = value === 'light' || value === 'system' ? value : 'dark';
		dark = mode === 'dark' || (mode === 'system' && !!window.matchMedia?.(systemMode).matches);
		document.documentElement.dataset.adminMode = dark ? 'dark' : 'light';
	}

	onMount(() => {
		try {
			applyTheme(localStorage.getItem(themeKey));
			applyDensity(localStorage.getItem(densityKey));
			applyMode(localStorage.getItem(modeKey));
		} catch {
			applyTheme('monochrome');
			applyDensity('comfort');
			applyMode(null);
		}
		const query = window.matchMedia?.(systemMode);
		const updateSystemMode = () => { if (mode === 'system') applyMode('system'); };
		query?.addEventListener('change', updateSystemMode);
		return () => query?.removeEventListener('change', updateSystemMode);
	});

	function save(key: string, value: string) {
		try {
			localStorage.setItem(key, value);
		} catch {
			// The preference still applies for this page.
		}
	}

	function syncAppearance(event: StorageEvent) {
		if (event.storageArea !== localStorage) return;
		if (event.key === themeKey || event.key === null) applyTheme(event.newValue);
		if (event.key === densityKey || event.key === null) applyDensity(event.newValue);
		if (event.key === modeKey || event.key === null) applyMode(event.newValue);
	}
</script>

<svelte:window onstorage={syncAppearance} />


<DropdownMenu.Root>
	<DropdownMenu.Trigger aria-label="Account menu" aria-describedby={identityId} title={user.email} disabled={loggingOut}
		class="flex min-w-0 items-center gap-2 rounded-md px-1.5 py-1 text-right transition-colors outline-none hover:bg-accent focus-visible:bg-accent data-[state=open]:bg-accent sm:gap-2.5">
		<span id={identityId} class="grid min-w-0 max-w-[clamp(5rem,26vw,15rem)]">
			<span class="truncate text-[13px] leading-4 font-medium tracking-tight text-foreground">{user.name}</span>
			<span class="truncate text-[11px] leading-[14px] text-muted-foreground">{user.email}</span>
		</span>
		<span aria-hidden="true" class="grid size-7 shrink-0 place-items-center rounded-full border border-border bg-card text-[10px] font-semibold tracking-tight text-foreground sm:size-8">{initials}</span>
	</DropdownMenu.Trigger>
	<DropdownMenu.Portal>
		<DropdownMenu.Content align="end" sideOffset={8} collisionPadding={8} class={panelClass + ' w-60 max-w-[calc(100vw-16px)]'}>
			<DropdownMenu.Item>
				{#snippet child({ props })}
					<a {...props} href="/account" class={itemClass}><Icon name="profile" />Account settings</a>
				{/snippet}
			</DropdownMenu.Item>
			<DropdownMenu.Separator class="my-1 border-t border-stone-200" />
			{@render preference('Theme', 'palette', themes, theme, (v) => { applyTheme(v); save(themeKey, theme); })}
			{@render preference('Color mode', dark ? 'moonSat' : 'sunLight', modes, mode, (v) => { applyMode(v); save(modeKey, mode); })}
			{@render preference('Layout density', 'layout', densities, density, (v) => { applyDensity(v); save(densityKey, density); })}
			<DropdownMenu.Separator class="my-1 border-t border-stone-200" />
			<DropdownMenu.Item class={itemClass} onSelect={logout} disabled={loggingOut}><Icon name="logOut" />Log out</DropdownMenu.Item>
		</DropdownMenu.Content>
	</DropdownMenu.Portal>
</DropdownMenu.Root>
{#if logoutError}<p role="alert" class="absolute right-3 top-full rounded border bg-card p-2 text-sm text-destructive">{logoutError}</p>{/if}

{#snippet preference(label: string, icon: 'palette' | 'moonSat' | 'sunLight' | 'layout', choices: {value: string; label: string}[], current: string, change: (value: string) => void)}
	<DropdownMenu.Sub>
		<DropdownMenu.SubTrigger class={itemClass} aria-label={label}>
			<Icon name={icon} />{label}
			<span class="ml-auto truncate text-xs text-muted-foreground">{choices.find((c) => c.value === current)?.label}</span>
			<Icon name="navArrowRight" class="size-3 text-muted-foreground" />
		</DropdownMenu.SubTrigger>
		<DropdownMenu.Portal>
			<DropdownMenu.SubContent collisionPadding={8} sideOffset={4} class={panelClass + ' min-w-32'}>
				<DropdownMenu.RadioGroup value={current} onValueChange={change} aria-label={label}>
					{#each choices as choice (choice.value)}
						<DropdownMenu.RadioItem value={choice.value} class={itemClass}>
							{choice.label}
							{#if current === choice.value}<Icon name="check" class="ml-auto size-3.5" />{/if}
						</DropdownMenu.RadioItem>
					{/each}
				</DropdownMenu.RadioGroup>
			</DropdownMenu.SubContent>
		</DropdownMenu.Portal>
	</DropdownMenu.Sub>
{/snippet}
