<script lang="ts">
	import { Calendar as Primitive } from 'bits-ui';
	import { buttonVariants } from '$lib/components/ui/button/index.js';
	import { cn } from '$lib/utils';

	let {
		value = $bindable(),
		...props
	}: Omit<Extract<Primitive.RootProps, { type: 'single' }>, 'type' | 'children'> = $props();

	const monthButton = buttonVariants({ variant: 'ghost', size: 'icon' });
</script>

<Primitive.Root {...props} type="single" bind:value class="p-2">
	{#snippet children({ months, weekdays })}
		<Primitive.Header class="flex items-center justify-between gap-2 pb-2">
			<Primitive.PrevButton class={monthButton}>
				<svg viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m10 4-4 4 4 4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" /></svg>
			</Primitive.PrevButton>
			<Primitive.Heading class="text-sm font-semibold text-foreground" />
			<Primitive.NextButton class={monthButton}>
				<svg viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m6 4 4 4-4 4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" /></svg>
			</Primitive.NextButton>
		</Primitive.Header>
		{#each months as month (month.value.toString())}
			<Primitive.Grid class="w-full table-fixed border-separate border-spacing-0.5">
				<Primitive.GridHead>
					<Primitive.GridRow>
						{#each weekdays as weekday, index (index)}
							<Primitive.HeadCell class="h-7 text-center text-[11px] font-medium text-muted-foreground">{weekday}</Primitive.HeadCell>
						{/each}
					</Primitive.GridRow>
				</Primitive.GridHead>
				<Primitive.GridBody>
					{#each month.weeks as week (week[0].toString())}
						<Primitive.GridRow>
							{#each week as date (date.toString())}
								<Primitive.Cell {date} month={month.value} class="p-0 text-center">
									<Primitive.Day class={cn(
										'grid aspect-square min-w-0 place-items-center rounded-sm text-[13px] tabular-nums outline-none',
										'data-[today]:not-data-[selected]:bg-muted data-[today]:font-semibold data-[outside-month]:not-data-[selected]:text-stone-400',
										'not-data-[selected]:hover:bg-accent not-data-[selected]:focus-visible:bg-accent focus-visible:underline data-[selected]:bg-primary data-[selected]:text-primary-foreground',
										'data-[disabled]:pointer-events-none data-[disabled]:opacity-35'
									)} />
								</Primitive.Cell>
							{/each}
						</Primitive.GridRow>
					{/each}
				</Primitive.GridBody>
			</Primitive.Grid>
		{/each}
	{/snippet}
</Primitive.Root>
