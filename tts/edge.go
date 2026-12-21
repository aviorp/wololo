package tts

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
)

const (
	EDGE_TIMEOUT      = 20 * time.Second
	EDGE_READ_LIMIT   = 1 << 20
	EDGE_MAX_ATTEMPTS = 2
	EDGE_MAX_AUDIO    = 8 << 20
	PATH_AUDIO        = "audio"
	PATH_TURN_END     = "turn.end"
)

type Synthesizer interface {
	Synthesize(ctx context.Context, text string) ([]byte, error)
}

// Edge synthesizes MP3 audio through the Edge "read aloud" websocket.
type Edge struct {
	voice string
	skew  clockSkew
}

var _ Synthesizer = (*Edge)(nil)

func NewEdge(voice string) *Edge { return &Edge{voice: voice} }

func (e *Edge) Synthesize(ctx context.Context, text string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, EDGE_TIMEOUT)
	defer cancel()

	var lastErr error
	for attempt := 0; attempt < EDGE_MAX_ATTEMPTS; attempt++ {
		audio, retry, err := e.synthesizeOnce(ctx, text)
		if err == nil {
			return audio, nil
		}
		lastErr = err
		if !retry {
			break
		}
	}
	return nil, lastErr
}

func (e *Edge) synthesizeOnce(ctx context.Context, text string) (audio []byte, retry bool, err error) {
	token, err := secMSGEC(e.skew.now())
	if err != nil {
		return nil, false, err
	}
	url := fmt.Sprintf("%s&ConnectionId=%s&Sec-MS-GEC=%s&Sec-MS-GEC-Version=%s", EDGE_WSSURL, newID(), token, EDGE_SEC_MSGEC_VERSION)
	header := http.Header{}
	header.Set("User-Agent", EDGE_USER_AGENT)
	header.Set("Origin", EDGE_ORIGIN)
	header.Set("Pragma", "no-cache")
	header.Set("Cache-Control", "no-cache")
	header.Set("Accept-Language", "en-US,en;q=0.9")
	header.Set("Cookie", "muid="+strings.ToUpper(newID())+";")

	conn, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header}) //nolint:bodyclose // coder/websocket owns the handshake body
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusForbidden {
			fixed := e.skew.adjustFromDate(resp.Header.Get("Date"))
			return nil, fixed, fmt.Errorf("edge tts rejected the request (HTTP 403, constants in tts/edge_const.go may be stale): %w", err)
		}
		return nil, false, fmt.Errorf("connecting to edge tts: %w", err)
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(EDGE_READ_LIMIT)

	if err := conn.Write(ctx, websocket.MessageText, []byte(configMessage())); err != nil {
		return nil, false, fmt.Errorf("sending edge tts config: %w", err)
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte(ssmlMessage(e.voice, text))); err != nil {
		return nil, false, fmt.Errorf("sending edge tts ssml: %w", err)
	}

	var buf bytes.Buffer
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			return nil, false, fmt.Errorf("reading edge tts: %w", err)
		}
		if typ == websocket.MessageText {
			if strings.Contains(string(data), "Path:"+PATH_TURN_END) {
				break
			}
			continue
		}
		chunk, err := audioChunk(data)
		if err != nil {
			return nil, false, err
		}
		if err := appendCapped(&buf, chunk); err != nil {
			return nil, false, err
		}
	}
	if buf.Len() == 0 {
		return nil, false, errors.New("edge tts returned no audio")
	}
	return buf.Bytes(), false, nil
}

func appendCapped(buf *bytes.Buffer, chunk []byte) error {
	if buf.Len()+len(chunk) > EDGE_MAX_AUDIO {
		return fmt.Errorf("edge tts audio exceeds %d bytes", EDGE_MAX_AUDIO)
	}
	buf.Write(chunk)
	return nil
}

// audioChunk extracts the payload of a binary frame: 2-byte header length, headers, audio.
func audioChunk(data []byte) ([]byte, error) {
	if len(data) < 2 {
		return nil, errors.New("edge tts binary frame too short")
	}
	hl := int(binary.BigEndian.Uint16(data[:2]))
	if hl+2 > len(data) {
		return nil, errors.New("edge tts binary frame header overruns the frame")
	}
	if !bytes.Contains(data[2:2+hl], []byte("Path:"+PATH_AUDIO)) {
		return nil, errors.New("edge tts binary frame is not audio")
	}
	return data[2+hl:], nil
}

func configMessage() string {
	return "X-Timestamp:" + timestamp() + "\r\n" +
		"Content-Type:application/json; charset=utf-8\r\n" +
		"Path:speech.config\r\n\r\n" +
		`{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"false","wordBoundaryEnabled":"false"},` +
		`"outputFormat":"` + EDGE_OUTPUT_FORMAT + `"}}}}` + "\r\n"
}

func ssmlMessage(voice, text string) string {
	return "X-RequestId:" + newID() + "\r\n" +
		"Content-Type:application/ssml+xml\r\n" +
		"X-Timestamp:" + timestamp() + "Z\r\n" + // the trailing Z is an upstream Edge quirk
		"Path:ssml\r\n\r\n" + buildSSML(voice, text)
}

func buildSSML(voice, text string) string {
	return "<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='en-US'>" +
		"<voice name='" + voice + "'><prosody pitch='+0Hz' rate='+0%' volume='+0%'>" +
		escapeSSML(text) + "</prosody></voice></speak>"
}

// escapeSSML escapes XML metacharacters and replaces control characters the service rejects.
func escapeSSML(text string) string {
	clean := strings.Map(func(r rune) rune {
		if (r >= 0 && r <= 8) || r == 11 || r == 12 || (r >= 14 && r <= 31) {
			return ' '
		}
		return r
	}, text)
	var b bytes.Buffer
	if err := xml.EscapeText(&b, []byte(clean)); err != nil {
		return ""
	}
	return b.String()
}

func timestamp() string {
	return time.Now().UTC().Format("Mon Jan 02 2006 15:04:05") + " GMT+0000 (Coordinated Universal Time)"
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
