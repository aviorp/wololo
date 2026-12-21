package tts

// Everything Microsoft may rotate lives here. When Edge TTS starts answering 403,
// compare these with constants.py and drm.py of github.com/rany2/edge-tts.
const (
	EDGE_BASE_URL             = "speech.platform.bing.com/consumer/speech/synthesize/readaloud"
	EDGE_TRUSTED_CLIENT_TOKEN = "6A5AA1D4EAFF4E9FB37E23D68491D6F4"
	EDGE_CHROMIUM_FULL        = "143.0.3650.75"
	EDGE_CHROMIUM_MAJOR       = "143"
	EDGE_SEC_MSGEC_VERSION    = "2-" + EDGE_CHROMIUM_FULL
	EDGE_ORIGIN               = "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold"
	EDGE_USER_AGENT           = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" +
		EDGE_CHROMIUM_MAJOR + ".0.0.0 Safari/537.36 Edg/" + EDGE_CHROMIUM_MAJOR + ".0.0.0"
	EDGE_OUTPUT_FORMAT = "audio-24khz-48kbitrate-mono-mp3"
	EDGE_WSSURL        = "wss://" + EDGE_BASE_URL + "/edge/v1?TrustedClientToken=" + EDGE_TRUSTED_CLIENT_TOKEN

	VOICE_HEBREW  = "he-IL-AvriNeural"
	VOICE_ENGLISH = "en-US-GuyNeural"
)
