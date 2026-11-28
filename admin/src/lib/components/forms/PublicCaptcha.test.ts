import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import PublicCaptcha from './PublicCaptcha.svelte';

function widget() {
	let id = 0;
	return {
		render: vi.fn((_target: Element, _options: Record<string, unknown>) => String(++id)),
		remove: vi.fn()
	};
}

function optionsOf(api: ReturnType<typeof widget>, i = 0) {
	return api.render.mock.calls[i][1] as Record<string, (...args: string[]) => unknown>;
}

function scriptFor(host: string) {
	const scripts = document.head.querySelectorAll<HTMLScriptElement>('script[src*="' + host + '"]');
	expect(scripts).toHaveLength(1);
	return scripts[0];
}

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	document.head.querySelectorAll('script[src*="/api.js"]').forEach(script => script.remove());
});

it('invalidates expired Turnstile tokens, retries and resets on a submission error', async () => {
	const api = widget();
	vi.stubGlobal('turnstile', api);
	const onToken = vi.fn();
	const view = render(PublicCaptcha, { props: { provider: 'turnstile', siteKey: 'site-key', onToken } });
	await waitFor(() => expect(api.render).toHaveBeenCalledTimes(1));
	const first = optionsOf(api);
	expect(first).toMatchObject({ action: 'form_submit', sitekey: 'site-key' });
	first.callback('solved');
	expect(onToken).toHaveBeenLastCalledWith('solved');
	first['expired-callback']();
	expect(await screen.findByRole('alert')).toHaveTextContent('Verification expired');
	expect(onToken).toHaveBeenLastCalledWith('');
	await fireEvent.click(screen.getByRole('button', { name: 'Retry verification' }));
	await waitFor(() => expect(api.render).toHaveBeenCalledTimes(2));
	expect(api.remove).toHaveBeenCalledWith('1');
	first.callback('obsolete');
	expect(onToken).not.toHaveBeenCalledWith('obsolete');
	optionsOf(api, 1).callback('fresh');
	await view.rerender({ provider: 'turnstile', siteKey: 'site-key', onToken, resetKey: 1 });
	await waitFor(() => expect(api.render).toHaveBeenCalledTimes(3));
	expect(onToken).toHaveBeenLastCalledWith('');
	expect(api.remove).toHaveBeenCalledWith('2');
	optionsOf(api, 2)['error-callback']();
	expect(await screen.findByRole('alert')).toHaveTextContent('Verification could not be completed');
	view.unmount();
	expect(api.remove).toHaveBeenCalledWith('3');
});

it('shares a single hCaptcha script until ready and removes only the widget that mounted', async () => {
	const firstToken = vi.fn();
	const secondToken = vi.fn();
	const first = render(PublicCaptcha, { props: { provider: 'hcaptcha', siteKey: 'one', onToken: firstToken } });
	const second = render(PublicCaptcha, { props: { provider: 'hcaptcha', siteKey: 'two', onToken: secondToken } });
	const script = scriptFor('js.hcaptcha.com');
	const url = new URL(script.src);
	expect(url.origin + url.pathname).toBe('https://js.hcaptcha.com/1/api.js');
	expect(url.searchParams.get('render')).toBe('explicit');
	expect(url.searchParams.get('recaptchacompat')).toBe('off');
	expect(document.querySelector('script[src*="cloudflare.com"]')).toBeNull();
	first.unmount();
	const api = widget();
	vi.stubGlobal('hcaptcha', api);
	const callback = url.searchParams.get('onload')!;
	Reflect.get(window, callback)();
	await waitFor(() => expect(api.render).toHaveBeenCalledTimes(1));
	expect(Reflect.has(window, callback)).toBe(false);
	const options = optionsOf(api);
	expect(options.sitekey).toBe('two');
	expect(options.action).toBeUndefined();
	options.callback('solved');
	expect(secondToken).toHaveBeenLastCalledWith('solved');
	options['chalexpired-callback']();
	expect(secondToken).toHaveBeenLastCalledWith('');
	expect(firstToken).not.toHaveBeenCalledWith('solved');
	second.unmount();
	expect(api.remove).toHaveBeenCalledExactlyOnceWith('1');
});

it('retries a blocked provider script and cancels a pending request on navigation', async () => {
	const onToken = vi.fn();
	const view = render(PublicCaptcha, { props: { provider: 'turnstile', siteKey: 'key', onToken } });
	const blocked = scriptFor('challenges.cloudflare.com');
	expect(new URL(blocked.src).pathname).toBe('/turnstile/v0/api.js');
	await fireEvent.error(blocked);
	expect(await screen.findByRole('alert')).toHaveTextContent('could not be completed');
	expect(blocked).not.toBeInTheDocument();
	await fireEvent.click(screen.getByRole('button', { name: 'Retry verification' }));
	const retry = scriptFor('challenges.cloudflare.com');
	expect(retry.src).not.toBe(blocked.src);
	const callback = new URL(retry.src).searchParams.get('onload')!;
	view.unmount();
	expect(retry).not.toBeInTheDocument();
	expect(Reflect.has(window, callback)).toBe(false);
	expect(onToken).toHaveBeenLastCalledWith('');
});

it('reports a missing site key without contacting either provider', () => {
	render(PublicCaptcha, { props: { provider: 'turnstile', siteKey: '', onToken: vi.fn() } });
	expect(screen.getByRole('alert')).toHaveTextContent('currently unavailable');
	expect(document.querySelector('script[src*="/api.js"]')).toBeNull();
});
