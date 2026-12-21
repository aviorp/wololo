package tts

import (
	"bytes"
	"encoding/binary"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestEscapeSSML(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "build archers", "build archers"},
		{"xml chars", `a < b & "c" > 'd'`, "a &lt; b &amp; &#34;c&#34; &gt; &#39;d&#39;"},
		{"injection attempt", `</prosody><voice name='x'>`, "&lt;/prosody&gt;&lt;voice name=&#39;x&#39;&gt;"},
		{"control chars replaced", "a\x0bb\x01c", "a b c"},
		{"hebrew kept", "תבנה קשתים", "תבנה קשתים"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := escapeSSML(tt.in); got != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestBuildSSML(t *testing.T) {
	got := buildSSML(VOICE_HEBREW, "a & b")
	for _, w := range []string{"name='he-IL-AvriNeural'", "a &amp; b", "<prosody", "</speak>"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %s", w, got)
		}
	}
}

func TestAudioChunk(t *testing.T) {
	frame := func(headers string, body []byte) []byte {
		b := binary.BigEndian.AppendUint16(nil, uint16(len(headers)))
		b = append(b, headers...)
		return append(b, body...)
	}
	tests := []struct {
		name    string
		data    []byte
		want    string
		wantErr bool
	}{
		{"audio", frame("X-RequestId:1\r\nPath:audio\r\nContent-Type:audio/mpeg", []byte("MP3")), "MP3", false},
		{"empty terminator", frame("X-RequestId:1\r\nPath:audio", nil), "", false},
		{"not audio", frame("Path:other", []byte("x")), "", true},
		{"too short", []byte{1}, "", true},
		{"header overrun", []byte{0, 200, 'a'}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := audioChunk(tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tt.wantErr)
			}
			if err == nil && string(got) != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestSecMSGECFormat(t *testing.T) {
	re := regexp.MustCompile(`^[0-9A-F]{16}-[0-9A-F]{64}$`)
	base := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		a, b     time.Time
		wantSame bool
	}{
		{"same 5 minute window", base, base.Add(4 * time.Minute), true},
		{"next window differs", base, base.Add(5 * time.Minute), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := secMSGEC(tt.a)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := secMSGEC(tt.b)
			if !re.MatchString(a) {
				t.Fatalf("bad token format: %s", a)
			}
			if (a == b) != tt.wantSame {
				t.Fatalf("a=%s b=%s wantSame=%v", a, b, tt.wantSame)
			}
		})
	}
}

func TestClockSkew(t *testing.T) {
	var c clockSkew
	if c.adjustFromDate("garbage") {
		t.Fatal("garbage date accepted")
	}
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC1123)
	if !c.adjustFromDate(future) {
		t.Fatal("valid date rejected")
	}
	if d := time.Until(c.now()); d < 59*time.Minute || d > 61*time.Minute {
		t.Fatalf("skew not applied: %v", d)
	}
}

func TestSecMSGECKnownAnswer(t *testing.T) {
	tests := []struct {
		unix int64
		want string
	}{
		{1700000000, "2CD23A2CA0B2595A-F3C846C370E05F9CC83ACC5F995C5F5D87A4D0F14CE8936A0F902E64099E38A2"},
		{1750000123, "B029A7426816F097-4579D112DC47FC3BF432B499C0A282F427C659474AF9BF5FA33CE2C003F9E9C2"},
		{1800001234, "D276AF2C12AD095A-193CE0408B550CA7AB9A021DB944A6DD4F0413E55BA2CACD138D2D6611AA080F"},
	}
	for _, tt := range tests {
		got, err := secMSGEC(time.Unix(tt.unix, 0))
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("unix %d: got %s want %s", tt.unix, got, tt.want)
		}
	}
}

func TestAppendCapped(t *testing.T) {
	var buf bytes.Buffer
	if err := appendCapped(&buf, make([]byte, EDGE_MAX_AUDIO)); err != nil {
		t.Fatalf("exactly the cap must pass: %v", err)
	}
	if err := appendCapped(&buf, []byte{1}); err == nil {
		t.Fatal("one byte over the cap must fail")
	}
}
