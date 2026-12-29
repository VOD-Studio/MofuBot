const WEB_TELEGRAM = "https://web.telegram.org";

/** 只识别外壳。Telegram 的启动参数不是登录凭据。 */
export const telegramLaunch = () => new URLSearchParams(location.search).get("telegram") === "1";

export function telegramReady() {
	if (!telegramLaunch()) return;
	const browser = window as Window & {
		TelegramWebviewProxy?: { postEvent: (type: string, data: string) => void };
		external: { notify?: (message: string) => void };
	};
	const type = "web_app_ready";
	if (browser.TelegramWebviewProxy) browser.TelegramWebviewProxy.postEvent(type, "");
	else if (browser.external?.notify) browser.external.notify(JSON.stringify({ eventType: type }));
	else if (window.parent !== window) window.parent.postMessage(JSON.stringify({ eventType: type, eventData: "" }), WEB_TELEGRAM);
}
