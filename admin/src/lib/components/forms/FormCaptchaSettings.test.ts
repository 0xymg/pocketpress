import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import FormCaptchaSettings from './FormCaptchaSettings.svelte';

afterEach(() => vi.unstubAllGlobals());

it('retains a saved provider without credentials and allows choosing an available provider', async () => {
	const fetch = vi.fn(async () => Response.json({ providers: [{ provider: 'turnstile', site_key: 'public-key' }] }));
	vi.stubGlobal('fetch', fetch);
	const onChange = vi.fn();
	render(FormCaptchaSettings, { props: { value: 'hcaptcha', onChange } });
	const trigger = screen.getByRole('button', { name: 'Spam protection' });
	await waitFor(() => expect(trigger).toHaveTextContent('hCaptcha (unconfigured)'));
	expect(fetch.mock.calls[0]).toContain('/api/admin/v1/forms/captcha-providers');
	expect(onChange).not.toHaveBeenCalled();
	await fireEvent.keyDown(trigger, { key: 'ArrowDown' });
	expect(await screen.findByRole('option', { name: 'hCaptcha (unconfigured)' })).toHaveAttribute('aria-disabled', 'true');
	await fireEvent.pointerUp(screen.getByRole('option', { name: 'Cloudflare Turnstile' }), { pointerType: 'mouse' });
	expect(onChange).toHaveBeenLastCalledWith('turnstile');
});

it('allows retrying a failed availability request without losing the saved choice', async () => {
	vi.stubGlobal('fetch', vi.fn()
		.mockRejectedValueOnce(new Error('offline'))
		.mockResolvedValueOnce(Response.json({ providers: [{ provider: 'hcaptcha', site_key: 'public-key' }] })));
	const onChange = vi.fn();
	render(FormCaptchaSettings, { props: { value: 'hcaptcha', onChange } });
	expect(await screen.findByRole('alert')).toHaveTextContent('Could not check provider availability');
	await fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
	await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
	expect(screen.getByRole('button', { name: 'Spam protection' })).toHaveTextContent('hCaptcha');
	expect(onChange).not.toHaveBeenCalled();
});
