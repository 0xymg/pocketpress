<script lang="ts">
	import { onMount } from 'svelte';
	import { HugeiconsIcon, type IconSvgElement } from '@hugeicons/svelte';
	import type { IconMotion } from '$lib/nav-icons';

	let {
		icon,
		motion,
		size = 16,
		strokeWidth = 2,
		class: className = ''
	}: {
		icon: IconSvgElement;
		motion: IconMotion[];
		size?: number;
		strokeWidth?: number;
		class?: string;
	} = $props();

	let root: HTMLSpanElement;

	onMount(() => {
		const host = root.closest('[data-animate-icon-root]') ?? root;
		const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)');
		let running: Animation[] = [];

		function stop() {
			for (const animation of running) animation.cancel();
			running = [];
		}

		function play() {
			if (reducedMotion?.matches) return;
			const svg = root.querySelector('svg');
			if (!svg || typeof svg.animate !== 'function') return;
			stop();
			for (const { target, frames, duration, delay, drawStroke } of motion) {
				const node = target === 'icon' ? svg : svg.children.item(target);
				if (!node) continue;
				let keyframes = frames;
				if (drawStroke && node instanceof SVGElement && 'getTotalLength' in node) {
					const length = (node as SVGGeometryElement).getTotalLength();
					keyframes = [
						{ ...frames[0], strokeDasharray: `${length}`, strokeDashoffset: `${length}` },
						{ ...frames[1], strokeDasharray: `${length}`, strokeDashoffset: '0' }
					];
				}
				running.push(node.animate(keyframes, { duration, delay, easing: 'ease-in-out' }));
			}
		}

		function onPointerEnter(event: Event) {
			if ((event as PointerEvent).pointerType !== 'touch') play();
		}

		function onFocus() {
			if (host.matches(':focus-visible')) play();
		}

		host.addEventListener('pointerenter', onPointerEnter);
		host.addEventListener('pointerdown', play);
		host.addEventListener('focus', onFocus);
		reducedMotion?.addEventListener('change', stop);
		return () => {
			host.removeEventListener('pointerenter', onPointerEnter);
			host.removeEventListener('pointerdown', play);
			host.removeEventListener('focus', onFocus);
			reducedMotion?.removeEventListener('change', stop);
			stop();
		};
	});
</script>

<span bind:this={root} class={`animated-hugeicon ${className}`} aria-hidden="true">
	<HugeiconsIcon {icon} {size} {strokeWidth} />
</span>

<style>
	.animated-hugeicon {
		display: inline-flex;
		line-height: 0;
	}

	.animated-hugeicon :global(svg),
	.animated-hugeicon :global(svg > *) {
		transform-box: fill-box;
		transform-origin: center;
	}
</style>
