<script lang="ts">
	import AnimateHugeicon from '$lib/components/icons/AnimateHugeicon.svelte';
	import { NAV_ICONS, NAV_ICON_SIZE, NAV_ICON_STROKE_WIDTH } from '$lib/nav-icons';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { cn } from '$lib/utils.js';
	import { auth } from '$lib/auth.svelte';
	import { activeKeyFromPath, NAV_ITEMS, type NavItem, type NavKey } from '$lib/nav';

	let { pathname, onNavigate }: { pathname: string; onNavigate?: () => void } = $props();
	const icons = { calendar: 'journal', templates: 'journal', profile: 'users', dashboard: 'grid', posts: 'journal', pages: 'pages', reviews: 'shieldCheck', media: 'mediaImage', forms: 'form', users: 'users', settings: 'settings' } as const;
	const id = $props.id();
	const activeKey = $derived(activeKeyFromPath(pathname));
	const visibleItems = $derived(NAV_ITEMS.filter((item) => !item.ownerOnly || auth.user?.role === 'owner'));
	let overrides = $state<{ path: string; open: Partial<Record<NavKey, boolean>> }>({ path: '', open: {} });

	function isActive(item: NavItem): boolean {
		return item.key === activeKey || !!item.children?.some((child) => child.key === activeKey);
	}

	function isExpanded(item: NavItem): boolean {
		return (overrides.path === pathname ? overrides.open[item.key] : undefined) ?? isActive(item);
	}

	function toggle(item: NavItem) {
		const open = overrides.path === pathname ? overrides.open : {};
		overrides = { path: pathname, open: { ...open, [item.key]: !isExpanded(item) } };
	}
</script>

<nav class="h-full min-h-0 w-full overflow-y-auto px-3.5 pt-1.5 pb-4 compact:px-2.5" aria-label="Primary">
	<ul class="space-y-0.5">
		{#each visibleItems as item (item.key)}
			{@const active = isActive(item)}
			{@const expanded = isExpanded(item)}
			<li class={item.key === 'users' ? 'mt-3 border-t border-border pt-3' : ''}>
				<div class={cn(
					'flex items-center rounded-md text-[13px] transition-colors compact:text-xs',
					active ? 'bg-accent font-medium text-accent-foreground' : 'text-muted-foreground hover:bg-control-hover hover:text-foreground'
				)}>
					<a
						href={item.href}
						onclick={onNavigate}
						aria-current={!item.children && active ? 'page' : undefined}
						class="flex min-h-8 min-w-0 flex-1 items-center gap-2.5 rounded-sm px-2.5 outline-none compact:min-h-7 compact:gap-2 focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-primary"
					>
						{#if NAV_ICONS[item.key]}
							<AnimateHugeicon icon={NAV_ICONS[item.key]!} size={NAV_ICON_SIZE} strokeWidth={NAV_ICON_STROKE_WIDTH} class="shrink-0" />
						{:else}
							<Icon name={icons[item.key]} class="size-[15px] shrink-0 opacity-85" />
						{/if}
						{item.label}
					</a>
					{#if item.children}
						<button
							type="button"
							class="grid size-7 shrink-0 place-items-center rounded-sm outline-none hover:bg-primary/10 focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-primary compact:size-[26px]"
							aria-label={`Toggle ${item.label} submenu`}
							aria-controls={`${id}-${item.key}`}
							aria-expanded={expanded}
							onclick={() => toggle(item)}
						>
							<svg class={cn('size-3.5 transition-transform', expanded && 'rotate-180')} viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m4 6 4 4 4-4" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
						</button>
					{/if}
				</div>
				{#if item.children}
					<ul id={`${id}-${item.key}`} hidden={!expanded} class="mt-1 mb-2 ml-4 space-y-0.5 border-l border-border pl-2">
						{#each item.children as child (child.key)}
							<li>
								<a
									href={child.href}
									onclick={onNavigate}
									aria-current={activeKey === child.key ? 'page' : undefined}
									class={cn(
										'flex min-h-7 items-center rounded-sm px-2 text-[13px] outline-none compact:min-h-6 compact:text-xs transition-colors focus-visible:ring-2 focus-visible:ring-primary',
										activeKey === child.key ? 'bg-primary/7 font-semibold text-primary' : 'text-stone-600 hover:bg-stone-100 hover:text-stone-900'
									)}
								>{child.label}</a>
							</li>
						{/each}
					</ul>
				{/if}
			</li>
		{/each}
	</ul>
</nav>
