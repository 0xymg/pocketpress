export type WidgetProvider = 'turnstile' | 'hcaptcha';

export interface CaptchaWidgetAPI {
	render: (target: HTMLElement, options: Record<string, unknown>) => string;
	remove: (id: string) => void;
}

const urls: Record<WidgetProvider, string> = {
	turnstile: 'https://challenges.cloudflare.com/turnstile/v0/api.js',
	hcaptcha: 'https://js.hcaptcha.com/1/api.js'
};
interface LoadingScript {
	ready: Promise<CaptchaWidgetAPI>;
	users: number;
	cancel: () => void;
}
const pending = new Map<WidgetProvider, LoadingScript>();
let attempt = 0;

type ProviderWindow = Window & Partial<Record<WidgetProvider, CaptchaWidgetAPI>>;

function load(provider: WidgetProvider, win: ProviderWindow): LoadingScript {
	const callback = `__ppCaptchaReady${++attempt}`;
	const script = document.createElement('script');
	const url = new URL(urls[provider]);
	url.searchParams.set('render', 'explicit');
	url.searchParams.set('onload', callback);
	if (provider === 'hcaptcha') url.searchParams.set('recaptchacompat', 'off');

	let cancel!: () => void;
	const ready = new Promise<CaptchaWidgetAPI>((resolve, reject) => {
		function cleanup() {
			clearTimeout(timer);
			script.onerror = null;
			Reflect.deleteProperty(win, callback);
			pending.delete(provider);
		}
		function fail() {
			cleanup();
			script.remove();
			reject(new Error('The verification service could not be loaded.'));
		}
		cancel = fail;
		const timer = window.setTimeout(fail, 20000);
		Reflect.set(win, callback, () => {
			const api = win[provider];
			if (!api?.render) return fail();
			cleanup();
			resolve(api);
		});
		script.async = true;
		script.src = url.href;
		script.onerror = fail;
		document.head.appendChild(script);
	});
	return { ready, cancel, users: 0 };
}

export function acquireCaptchaWidget(provider: WidgetProvider) {
	const win: ProviderWindow = window;
	let script = pending.get(provider);
	if (!script) {
		const existing = win[provider];
		if (existing?.render) return { ready: Promise.resolve(existing), release() {} };
		script = load(provider, win);
		pending.set(provider, script);
	}
	script.users++;
	return {
		ready: script.ready,
		release() {
			script.users--;
			if (!script.users && pending.get(provider) === script) script.cancel();
		}
	};
}
