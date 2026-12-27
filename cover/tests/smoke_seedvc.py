"""镜像构建时用临时生成的小模型验证真实的本地加载和推理接口。"""

import sys
from pathlib import Path
from tempfile import TemporaryDirectory

import torch
from transformers import AutoFeatureExtractor, WhisperConfig, WhisperFeatureExtractor, WhisperModel

from cover.audio import RATE
from cover.seedvc import _load_inference


def smoke(code, folder):
    inference = _load_inference(code, folder)
    from modules.bigvgan.bigvgan import BigVGAN
    from modules.bigvgan.env import AttrDict

    audio = inference.torchaudio.functional.resample(torch.zeros(1, RATE // 2), RATE, 16000)
    fbank = inference.torchaudio.compliance.kaldi.fbank(audio, num_mel_bins=80, dither=0, sample_frequency=16000)
    assert fbank.shape == (48, 80) and torch.isfinite(fbank).all()

    whisper = folder / "whisper"
    config = WhisperConfig(
        vocab_size=32, d_model=8, encoder_layers=1, decoder_layers=1,
        encoder_attention_heads=2, decoder_attention_heads=2, encoder_ffn_dim=16, decoder_ffn_dim=16,
        max_source_positions=50, pad_token_id=0, bos_token_id=1, eos_token_id=2, decoder_start_token_id=1,
    )
    WhisperModel(config).half().save_pretrained(whisper)
    WhisperFeatureExtractor(chunk_length=1).save_pretrained(whisper)
    # 使用固定提交的 Seed-VC 传给 Whisper 的参数。
    model = WhisperModel.from_pretrained(whisper, torch_dtype=torch.float16).to("cpu")
    del model.decoder
    extract = AutoFeatureExtractor.from_pretrained(whisper)
    inputs = extract([audio[0].numpy()], return_tensors="pt", return_attention_mask=True, sampling_rate=16000)
    features = model._mask_input_features(inputs.input_features, attention_mask=inputs.attention_mask)
    output = model.encoder(
        features.to(model.encoder.dtype), head_mask=None,
        output_attentions=False, output_hidden_states=False, return_dict=True,
    ).last_hidden_state
    assert output.shape == (1, 50, 8) and output.dtype == torch.float32 and torch.isfinite(output).all()

    vocoder = folder / "bigvgan"
    h = AttrDict(
        num_mels=4, upsample_initial_channel=8, upsample_rates=[2], upsample_kernel_sizes=[4],
        resblock="1", resblock_kernel_sizes=[3], resblock_dilation_sizes=[[1]],
        activation="snakebeta", snake_logscale=True,
    )
    BigVGAN(h).save_pretrained(vocoder)
    generator = BigVGAN.from_pretrained(vocoder, use_cuda_kernel=False)
    generator.remove_weight_norm()
    output = generator.eval()(torch.zeros(1, 4, 8))
    assert output.shape == (1, 1, 16) and torch.isfinite(output).all()


if __name__ == "__main__":
    torch.set_num_threads(1)
    with TemporaryDirectory() as folder, torch.no_grad():
        smoke(Path(sys.argv[1]).resolve(), Path(folder))
    print("Seed-VC: TorchAudio, Whisper and BigVGAN offline smoke passed")
