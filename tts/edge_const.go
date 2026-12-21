package tts

// Everything Microsoft may rotate lives here. When Edge TTS starts answering 403,
// compare these with constants.py and drm.py of github.com/rany2/edge-tts.
const (
	edgeBaseURL            = "speech.platform.bing.com/consumer/speech/synthesize/readaloud"
	edgeTrustedClientToken = "6A5AA1D4EAFF4E9FB37E23D68491D6F4"
	edgeChromiumFull       = "143.0.3650.75"
	edgeChromiumMajor      = "143"
	edgeSecMSGECVersion    = "2-" + edgeChromiumFull
	edgeOrigin             = "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold"
	edgeUserAgent          = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" +
		edgeChromiumMajor + ".0.0.0 Safari/537.36 Edg/" + edgeChromiumMajor + ".0.0.0"
	edgeOutputFormat = "audio-24khz-48kbitrate-mono-mp3"
	edgeWSSURL       = "wss://" + edgeBaseURL + "/edge/v1?TrustedClientToken=" + edgeTrustedClientToken

	VOICE_HEBREW  = "he-IL-AvriNeural"
	VOICE_ENGLISH = "en-US-GuyNeural"
)
