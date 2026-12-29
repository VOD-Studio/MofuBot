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

const (
	// Telegram 服务端仅对约 1 MiB 以内的 Ogg/Opus 语音自动生成竖条波形；留出余量应对 VBR 峰值。
	tgVoiceWaveformBudget = 920 << 10
	tgVoiceMaxBitrate     = 64000
	tgVoiceMinBitrate     = 32000
	// 多包合页（每页约 1 秒 / 50 包）后 Ogg 页头与分段表开销约 0.6 kbps，留少许余量。
	tgVoiceOggOverheadBps = 1200
	tgVoicePacketsPerPage = 50
)

// telegramVoiceBitrate 按音频时长选择 Opus 单声道码率：
// 短语音与副歌保持 64 kbps 高音质；较长歌曲动态收紧至 ~920 KiB 以内以便 Telegram 全端自动生成波形，
// 最低保底 32 kbps 以免超长歌曲音质发闷。
func telegramVoiceBitrate(durationSec float64) int {
	if durationSec <= 0 {
		return tgVoiceMaxBitrate
	}
	target := int(float64(tgVoiceWaveformBudget*8)/durationSec) - tgVoiceOggOverheadBps
	return min(tgVoiceMaxBitrate, max(tgVoiceMinBitrate, target))
}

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
	if err := enc.SetBitrate(telegramVoiceBitrate(pcm.durationSec)); err != nil {
		return nil, 0, err
	}
	var buf bytes.Buffer
	w, err := ogg.NewWriter(&buf, rate, 1)
	if err != nil {
		return nil, 0, err
	}
	serial := w.Serial()
	pageSeq := w.PageCount()
	var granule uint64
	var pageSegs []byte
	var pagePayload []byte
	pagePackets := 0
	emitPage := func(eos bool) {
		var headerType byte
		if eos {
			headerType = ogg.PageFlagEOS
		}
		page := ogg.Page{
			HeaderType:   headerType,
			GranulePos:   granule,
			SerialNumber: serial,
			PageSequence: pageSeq,
			Segments:     pageSegs,
			Payload:      pagePayload,
		}
		buf.Write(page.Encode())
		pageSeq++
		pageSegs = pageSegs[:0]
		pagePayload = pagePayload[:0]
		pagePackets = 0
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
		segs := ogg.BuildSegmentTable(n)
		if pagePackets > 0 && (last || len(pageSegs)+len(segs) > 255 || pagePackets >= tgVoicePacketsPerPage) {
			emitPage(false)
		}
		pageSegs = append(pageSegs, segs...)
		pagePayload = append(pagePayload, packet[:n]...)
		granule += uint64(used)
		pagePackets++
		used = 0
		if last {
			// 末页单独承载最后一个包并标 EOS，避免多包 EOS 页触发解码器提前截断，同时按实际样本数裁去补齐静音。
			emitPage(true)
		}
		return nil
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
		if buf.Len()+len(pagePayload) > 50<<20 {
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
	samples := int(granule) + used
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
	durationSec           float64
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
		return voiceSamples{source: d, rate: d.SampleRate(), channels: 2, width: 2, durationSec: mp3DurationSeconds(data)}, nil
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
			p.durationSec = float64(size) / float64(p.width*p.channels*p.rate)
			return p, nil
		}
		rest = b[min(len(b), size+size%2):]
	}
	return voiceSamples{}, invalid
}

var (
	mpeg1L3Bitrates = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	mpeg2L3Bitrates = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	mpeg1Rates      = [4]int{44100, 48000, 32000, 0}
	mpeg2Rates      = [4]int{22050, 24000, 16000, 0}
	mpeg25Rates     = [4]int{11025, 12000, 8000, 0}
)

// mp3DurationSeconds 扫描 MPEG Layer III 帧头估算音频总时长（零堆分配，兼容 CBR 与 VBR）。
func mp3DurationSeconds(data []byte) float64 {
	var total float64
	synced := false
	for i := 0; i+4 <= len(data); {
		if data[i] != 0xff || data[i+1]&0xe0 != 0xe0 {
			i++
			continue
		}
		ver := (data[i+1] >> 3) & 0x03
		layer := (data[i+1] >> 1) & 0x03
		if ver == 1 || layer != 1 {
			i++
			continue
		}
		brIdx := (data[i+2] >> 4) & 0x0f
		srIdx := (data[i+2] >> 2) & 0x03
		pad := int((data[i+2] >> 1) & 0x01)
		var kbps, sampleRate, samples, factor int
		if ver == 3 {
			kbps, sampleRate, samples, factor = mpeg1L3Bitrates[brIdx], mpeg1Rates[srIdx], 1152, 144000
		} else {
			kbps, samples, factor = mpeg2L3Bitrates[brIdx], 576, 72000
			if ver == 2 {
				sampleRate = mpeg2Rates[srIdx]
			} else {
				sampleRate = mpeg25Rates[srIdx]
			}
		}
		if kbps == 0 || sampleRate == 0 {
			i++
			continue
		}
		frameLen := (factor*kbps)/sampleRate + pad
		if frameLen < 4 || i+frameLen > len(data) {
			i++
			continue
		}
		// 首次对齐时校验下一帧同步字节，避免前导杂数据里的伪 0xFF 0xEx 造成整体失步。
		if !synced && i+frameLen < len(data) {
			if i+frameLen+2 > len(data) || data[i+frameLen] != 0xff || data[i+frameLen+1]&0xe0 != 0xe0 {
				i++
				continue
			}
		}
		synced = true
		total += float64(samples) / float64(sampleRate)
		i += frameLen
	}
	return total
}
