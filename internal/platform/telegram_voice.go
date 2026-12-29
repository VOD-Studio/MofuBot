package platform

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/hajimehoshi/go-mp3"
	"github.com/thesyncim/gopus"
	"github.com/thesyncim/gopus/container/ogg"
)

// Telegram 的录音用单声道 Ogg/Opus。只在发送时转换，不改歌单，也不展开整首歌的 PCM。
func telegramVoice(ctx context.Context, mime string, data []byte) ([]byte, int, error) {
	pcm, err := voicePCM(mime, data)
	if err != nil {
		return nil, 0, fmt.Errorf("读取语音失败：%w", err)
	}
	const rate = 48000
	enc, err := gopus.NewEncoder(gopus.EncoderConfig{SampleRate: rate, Channels: 1, Application: gopus.ApplicationAudio})
	if err != nil {
		return nil, 0, err
	}
	var buf bytes.Buffer
	w, err := ogg.NewWriter(&buf, rate, 1)
	if err != nil {
		return nil, 0, err
	}
	var frame [rate / 50]float32 // 20 毫秒
	var packet [4000]byte
	used := 0
	flush := func(last bool) error {
		clear(frame[used:])
		n, err := enc.Encode(frame[:], packet[:])
		if err != nil {
			return err
		}
		if last {
			// Close 会另写空结束页。libopusfile 只在带 EOS 的音频页裁去补齐的静音。
			page := ogg.Page{
				HeaderType:   ogg.PageFlagEOS,
				GranulePos:   w.GranulePos() + uint64(used),
				SerialNumber: w.Serial(),
				PageSequence: w.PageCount(),
				Segments:     ogg.BuildSegmentTable(n),
				Payload:      packet[:n],
			}
			buf.Write(page.Encode())
			return nil
		}
		err = w.WritePacket(packet[:n], used)
		used = 0
		return err
	}
	// 相位跨块保留，用整数跟踪采样位置，避免 44.1 kHz 的长录音逐帧积累误差。
	var raw [8192]byte
	var prev float32
	phase := 0
	stride := pcm.width * pcm.channels
	for {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		if buf.Len() > 50<<20 {
			return nil, 0, errors.New("转码后的语音超过 Telegram 的 50 MB 上限")
		}
		n, err := io.ReadFull(pcm.source, raw[:len(raw)/stride*stride])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil, 0, err
		}
		if n%stride != 0 {
			return nil, 0, errors.New("语音数据不完整")
		}
		for i := 0; i < n; i += stride {
			next := pcm.sample(raw[i:])
			if pcm.channels == 2 {
				next = (next + pcm.sample(raw[i+pcm.width:])) / 2
			}
			for phase < rate {
				frame[used] = prev + (next-prev)*(float32(phase)/rate)
				phase += pcm.rate
				used++
				if used == len(frame) {
					if err := flush(false); err != nil {
						return nil, 0, err
					}
				}
			}
			phase -= rate
			prev = next
		}
		if err != nil {
			break
		}
	}
	samples := int(w.GranulePos()) + used
	if samples == 0 {
		return nil, 0, errors.New("没有可发送的语音")
	}
	// 补足 Opus 编码延迟，保留最后一帧里的尾音。末页只记实际样本数。
	for left := used + ogg.DefaultPreSkip; left > 0; left -= len(frame) {
		clear(frame[used:min(left, len(frame))])
		used = min(left, len(frame))
		if err := flush(left <= len(frame)); err != nil {
			return nil, 0, err
		}
	}
	return buf.Bytes(), max(1, (samples+rate/2)/rate), nil
}

type voiceSamples struct {
	source                io.Reader
	rate, channels, width int
	floating              bool
}

func (p voiceSamples) sample(b []byte) float32 {
	switch p.width {
	case 1:
		return (float32(b[0]) - 128) / 128
	case 2:
		return float32(int16(binary.LittleEndian.Uint16(b))) / (1 << 15)
	case 3:
		return float32(int32(b[0])<<8|int32(b[1])<<16|int32(b[2])<<24) / (1 << 31)
	}
	v := binary.LittleEndian.Uint32(b)
	if p.floating {
		return math.Float32frombits(v)
	}
	return float32(int32(v)) / (1 << 31)
}

func voicePCM(mime string, data []byte) (voiceSamples, error) {
	if mime == "audio/mpeg" || mime == "audio/mp3" {
		// 跳过 ID3 封面等元数据，不让解码器按文件头声明的长度另分配一份。
		for len(data) >= 10 && string(data[:3]) == "ID3" {
			size := 0
			for _, b := range data[6:10] {
				size = size<<7 | int(b)
			}
			if size > len(data)-10 {
				return voiceSamples{}, errors.New("MP3 标签不完整")
			}
			data = data[10+size:]
		}
		// 只顺序读，不建全曲的跳转索引。解码结果固定为 16 位双声道。
		d, err := mp3.NewDecoder(io.NopCloser(bytes.NewReader(data)))
		if err != nil {
			return voiceSamples{}, err
		}
		return voiceSamples{source: d, rate: d.SampleRate(), channels: 2, width: 2}, nil
	}
	invalid := errors.New("需要单声道或双声道的 PCM WAV 录音")
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return voiceSamples{}, invalid
	}
	var p voiceSamples
	le := binary.LittleEndian
	// fmt 和 data 之间可以有封面、歌词等其他块，奇数长度的块补齐到偶数。
	for rest := data[12:]; len(rest) >= 8; {
		id, size := string(rest[:4]), int(le.Uint32(rest[4:]))
		b := rest[8:]
		if id == "data" && uint32(size) == math.MaxUint32 {
			size = len(b) // 流式输出的 WAV 没有回填长度
		}
		if size < 0 || size > len(b) {
			return voiceSamples{}, invalid
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return voiceSamples{}, invalid
			}
			kind := le.Uint16(b)
			if kind == 0xfffe && size >= 40 { // WAVEFORMATEXTENSIBLE
				kind = le.Uint16(b[24:])
			}
			p.channels, p.rate = int(le.Uint16(b[2:])), int(le.Uint32(b[4:]))
			bits := int(le.Uint16(b[14:]))
			pcm := kind == 1 && bits >= 8 && bits <= 32 && bits%8 == 0
			p.floating = kind == 3 && bits == 32
			if (!pcm && !p.floating) || p.channels < 1 || p.channels > 2 || p.rate < 8000 || p.rate > 384000 {
				return voiceSamples{}, invalid
			}
			p.width = bits / 8
		case "data":
			if p.width == 0 {
				return voiceSamples{}, invalid
			}
			p.source = bytes.NewReader(b[:size])
			return p, nil
		}
		rest = b[min(len(b), size+size%2):]
	}
	return voiceSamples{}, invalid
}
