import { apiRequest } from "@/common/api";
import { type AudiobookshelfTestRequest, type AudiobookshelfTestResponse, type Config, type PresenceStatus } from "@/config/types";

export async function getConfig() {
	return await apiRequest<Config>("GET", "config");
}

export async function putConfig(config: Config) {
	return await apiRequest<Config>("PUT", "config", config);
}

export async function getConfigAutostart() {
	return await apiRequest<boolean>("GET", "config/autostart");
}

export async function putConfigAutostart(enabled: boolean) {
	return await apiRequest<boolean>("PUT", "config/autostart", enabled);
}

export async function testAudiobookshelfConnection(request: AudiobookshelfTestRequest) {
	return await apiRequest<AudiobookshelfTestResponse>("POST", "audiobookshelf/test", request);
}

export async function getPresenceStatus() {
	return await apiRequest<PresenceStatus>("GET", "status");
}
