package platform

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/thesyncim/gopus"
	"github.com/thesyncim/gopus/container/ogg"

	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/protocol"
)

type voiceUpload struct {
	duration string
	data     []byte
}

func telegramVoiceSender(t *testing.T) func(string, []byte) voiceUpload {
	t.Helper()
	uploads := make(chan voiceUpload, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /botTOK/sendVoice", func(w http.ResponseWriter, r *http.Request) {
		file, head, err := r.FormFile("voice")
		if err != nil {
			t.Error(err)
			return
		}
		defer file.Close()
		if head.Filename != "voice.ogg" || head.Header.Get("Content-Type") != "audio/ogg" || r.FormValue("chat_id") != "11" || r.FormValue("message_thread_id") != "27" {
			t.Errorf("语音附件或发送位置错误：%v %v", head, r.MultipartForm.Value)
		}
		data, err := io.ReadAll(file)
		if err != nil {
			t.Error(err)
			return
		}
		uploads <- voiceUpload{r.FormValue("duration"), data}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":12}}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	tg := &telegram{token: "TOK", base: srv.URL}
	return func(mime string, data []byte) voiceUpload {
		t.Helper()
		id, err := tg.send(t.Context(), outgoing{ChatOutgoing: protocol.ChatOutgoing{RoomID: "11/27", Voice: dataURL(mime, data)}})
		if err != nil || id != "12" {
			t.Fatalf("发送 %s 失败：%q %v", mime, id, err)
		}
		return <-uploads
	}
}

func TestTelegramVoice(t *testing.T) {
	// 末尾不足一帧，补上编码延迟后会跨到下一帧。
	wav := llm.Silence(1017 * time.Millisecond)
	for i := 44; i < len(wav.Data); i += 2 {
		wav.Data[i+1] = byte(i * 3)
	}
	send := telegramVoiceSender(t)
	encoded := send(wav.MIME, wav.Data)
	if encoded.duration != "1" {
		t.Fatalf("时长不符：%s", encoded.duration)
	}
	stream, err := ogg.NewReader(bytes.NewReader(encoded.data))
	if err != nil || stream.Channels() != 1 || stream.SampleRate() != 48000 {
		t.Fatalf("应是 48 kHz 单声道 Ogg/Opus：%v", err)
	}
	decoder, err := gopus.NewDecoder(gopus.DefaultDecoderConfig(48000, 1))
	if err != nil {
		t.Fatal(err)
	}
	var pos uint64
	var pcm [960]float32
	var heard bool
	for !stream.EOF() {
		packet, at, err := stream.ReadPacket()
		if err != nil {
			t.Fatalf("结束页必须包含最后一帧语音：%v", err)
		}
		n, err := decoder.Decode(packet, pcm[:])
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range pcm[:n] {
			heard = heard || v > 0.01 || v < -0.01
		}
		pos = at
	}
	if !heard || pos-uint64(stream.PreSkip()) != uint64(len(wav.Data)-44)/2*3 {
		t.Fatalf("转码丢失声音或尾帧：有声音=%t 末尾=%d", heard, pos)
	}
	if !bytes.Equal(send("audio/ogg", encoded.data).data, encoded.data) {
		t.Error("已有的 Ogg 语音不应重复转码")
	}
}

func TestTelegramMP3(t *testing.T) {
	// MPEG-1 Layer III，128 kbps、44.1 kHz 双声道静音帧，带一个空 ID3 标签。
	frame := make([]byte, 417)
	copy(frame, "\xff\xfb\x90\x00")
	sound := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), bytes.Repeat(frame, 40)...)
	send := telegramVoiceSender(t)
	encoded := send("audio/mpeg", sound)
	if encoded.duration != "1" {
		t.Fatalf("MP3 转码时长：%s", encoded.duration)
	}
	checkVoiceLength(t, encoded.data, (40*1152*48000+44100-1)/44100)
}

func TestTelegramVoiceTail(t *testing.T) {
	// 只有一帧、补齐编码延迟正好一帧、原声恰好一帧。
	for _, d := range []time.Duration{time.Millisecond, 13500 * time.Microsecond, 20 * time.Millisecond} {
		t.Run(d.String(), func(t *testing.T) {
			wav := llm.Silence(d)
			data, _, err := telegramVoice(t.Context(), wav.MIME, wav.Data)
			if err != nil {
				t.Fatal(err)
			}
			checkVoiceLength(t, data, uint64(len(wav.Data)-44)/2*3)
		})
	}
}

func checkVoiceLength(t *testing.T, data []byte, want uint64) {
	t.Helper()
	stream, err := ogg.NewReader(bytes.NewReader(data))
	if err != nil || stream.Channels() != 1 || stream.SampleRate() != 48000 {
		t.Fatalf("应发出 48 kHz 单声道 Ogg/Opus：%v", err)
	}
	for !stream.EOF() {
		if _, _, err := stream.ReadPacket(); err != nil {
			t.Fatalf("结束页必须包含最后一帧语音：%v", err)
		}
	}
	if got := stream.GranulePos() - uint64(stream.PreSkip()); got != want {
		t.Fatalf("语音样本数：得到 %d，预期 %d", got, want)
	}
}

func TestTelegramInvalidVoice(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	wav := llm.Silence(time.Second)
	if _, _, err := telegramVoice(ctx, wav.MIME, wav.Data); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消后不再处理剩下的录音：%v", err)
	}
	for _, sample := range []llm.Sound{
		{MIME: wav.MIME, Data: wav.Data[:50]},
		{MIME: "audio/mpeg", Data: []byte("ID3\x04\x00\x00\x7f\x7f\x7f\x7f")},
		llm.Silence(0),
	} {
		if _, _, err := telegramVoice(t.Context(), sample.MIME, sample.Data); err == nil {
			t.Errorf("不应把空白或不完整的 %s 当作语音发出", sample.MIME)
		}
	}
}
