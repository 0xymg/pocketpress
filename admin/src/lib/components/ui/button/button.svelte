<script lang="ts" module>
	import type { WithElementRef } from '$lib/utils.js';
	import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
	import { tv, type VariantProps } from 'tailwind-variants';

	export const buttonVariants = tv({
		base: [
			'inline-flex shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-button border border-transparent',
			'text-[length:var(--control-font-size)] leading-none font-medium tracking-tight outline-none',
			'transition-[background-color,border-color,color,box-shadow] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
			'disabled:pointer-events-none disabled:opacity-50 aria-disabled:pointer-events-none aria-disabled:opacity-50',
			'[&_svg]:pointer-events-none [&_svg]:size-[15px] [&_svg]:shrink-0'
		],
		variants: {
			variant: {
				default: 'border-control-border bg-control text-foreground shadow-button hover:border-control-border-hover hover:bg-control-hover active:shadow-none',
				primary: 'border-primary bg-primary text-primary-foreground shadow-button-primary hover:border-primary-hover hover:bg-primary-hover active:shadow-none',
				destructive: 'border-red-300 bg-red-100 text-red-800 hover:border-destructive hover:bg-red-300',
				outline: 'border-control-border bg-control text-foreground shadow-button hover:border-control-border-hover hover:bg-control-hover data-[state=open]:bg-control-hover active:shadow-none',
				secondary: 'bg-secondary text-secondary-foreground hover:bg-control-hover active:bg-accent',
				ghost: 'text-muted-foreground hover:bg-control-hover hover:text-foreground aria-pressed:bg-accent aria-pressed:text-foreground',
				link: 'text-foreground underline-offset-4 hover:underline'
			},
			size: {
				default: 'h-[var(--control-height)] px-3 compact:px-2.5',
				sm: 'h-[var(--control-height-sm)] px-2.5 text-xs',
				lg: 'h-[var(--control-height-lg)] px-4',
				icon: 'size-[var(--control-height-sm)] p-0'
			}
		},
		defaultVariants: {
			variant: 'default',
			size: 'default'
		}
	});

	export type ButtonVariant = VariantProps<typeof buttonVariants>['variant'];
	export type ButtonSize = VariantProps<typeof buttonVariants>['size'];

	export type ButtonProps = WithElementRef<HTMLButtonAttributes> &
		WithElementRef<HTMLAnchorAttributes> & {
			variant?: ButtonVariant;
			size?: ButtonSize;
		};
</script>

<script lang="ts">
	import { cn } from '$lib/utils.js';

	let {
		class: className,
		variant = 'default',
		size = 'default',
		ref = $bindable(null),
		href = undefined,
		type = 'button',
		disabled,
		children,
		...restProps
	}: ButtonProps = $props();
</script>

{#if href}
	<a
		bind:this={ref}
		class={cn(buttonVariants({ variant, size }), className)}
		href={disabled ? undefined : href}
		aria-disabled={disabled}
		role={disabled ? 'link' : undefined}
		tabindex={disabled ? -1 : undefined}
		{...restProps}
	>
		{@render children?.()}
	</a>
{:else}
	<button
		bind:this={ref}
		class={cn(buttonVariants({ variant, size }), className)}
		{type}
		{disabled}
		{...restProps}
	>
		{@render children?.()}
	</button>
{/if}
