import glob
import json
import os
import subprocess
import sys
import tempfile
import traceback

os.environ.setdefault("HF_HUB_DISABLE_PROGRESS_BARS", "1")
os.environ.setdefault("TQDM_DISABLE", "1")

import numpy as np


def load_wav_16k(path: str):
    import soundfile as sf
    from scipy.signal import resample_poly

    try:
        data, sr = sf.read(path, dtype="float32", always_2d=False)
    except Exception:
        # Fallback through ffmpeg for WebM/M4A/Opus browser recordings.
        with tempfile.NamedTemporaryFile(suffix=".wav", delete=False) as tmp:
            tmp_wav = tmp.name
        try:
            proc = subprocess.run(
                [
                    "ffmpeg",
                    "-y",
                    "-loglevel",
                    "error",
                    "-i",
                    path,
                    "-ac",
                    "1",
                    "-ar",
                    "16000",
                    "-acodec",
                    "pcm_s16le",
                    tmp_wav,
                ],
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                timeout=15,
            )
            if proc.returncode != 0:
                raise RuntimeError(proc.stderr.decode("utf-8", errors="ignore").strip() or "ffmpeg decode failed")
            data, sr = sf.read(tmp_wav, dtype="float32", always_2d=False)
        finally:
            try:
                os.unlink(tmp_wav)
            except OSError:
                pass

    if data.ndim > 1:
        data = data.mean(axis=1)
    data = np.asarray(data, dtype=np.float32)

    if sr != 16000 and len(data) > 0:
        from math import gcd

        g = gcd(int(sr), 16000)
        up = 16000 // g
        down = int(sr) // g
        data = resample_poly(data, up, down).astype(np.float32)
        sr = 16000

    duration_sec = float(len(data)) / float(sr) if sr > 0 else 0.0
    if len(data) == 0:
        return data, duration_sec

    # Trim dead silence frames while preserving active speech (up to 15s for fast embedding).
    frame_len = 320  # 20ms at 16 kHz
    n_frames = len(data) // frame_len
    if n_frames > 10:
        frames = data[: n_frames * frame_len].reshape(n_frames, frame_len)
        rms = np.sqrt(np.mean(frames * frames, axis=1) + 1e-12)
        peak_rms = float(np.max(rms))
        if peak_rms > 0.004:
            thresh = max(0.003, peak_rms * 0.08)
            active = rms >= thresh
            if np.any(active):
                # Dilate by 2 frames (~40ms) around voiced frames so consonants stay intact.
                padded = np.pad(active, (2, 2), mode="constant", constant_values=False)
                keep = (
                    padded[:-4]
                    | padded[1:-3]
                    | padded[2:-2]
                    | padded[3:-1]
                    | padded[4:]
                )
                voiced = frames[keep].reshape(-1)
                if len(voiced) >= 4800:  # >= 0.3s of speech
                    data = voiced

    max_samples = 16000 * 15
    if len(data) > max_samples:
        data = data[:max_samples]

    # Peak-normalize softly so quiet desk recordings match close-mic enrollment clips.
    peak = float(np.max(np.abs(data))) if len(data) > 0 else 0.0
    if peak > 0.005:
        data = data * min(0.95 / peak, 12.0)

    return data.astype(np.float32), duration_sec


def load_campplus_encoder(model_id: str):
    import mlx.core as mx
    from huggingface_hub import snapshot_download
    from mlx_audio.tts.models.chatterbox_turbo.models.s3gen.xvector import CAMPPlus

    try:
        model_dir = snapshot_download(model_id, local_files_only=True)
    except Exception:
        model_dir = snapshot_download(model_id, allow_patterns=["*s3gen*", "*model*.safetensors", "config.json"])

    encoder = CAMPPlus(
        feat_dim=80,
        embedding_size=192,
        growth_rate=32,
        bn_size=4,
        init_channels=128,
    )

    raw_weights = {}
    st_files = sorted(glob.glob(os.path.join(model_dir, "*.safetensors")))
    for st_path in st_files:
        loaded = mx.load(st_path)
        for k, v in loaded.items():
            if k.startswith("s3gen.speaker_encoder."):
                raw_weights[k[len("s3gen.speaker_encoder.") :]] = v
            elif k.startswith("speaker_encoder."):
                raw_weights[k[len("speaker_encoder.") :]] = v

    if not raw_weights:
        raise RuntimeError(f"no speaker_encoder weights found in {model_dir}")

    needs_sanitize = any(
        k.startswith("xvector.") or k.startswith("head.shortcut.0") for k in raw_weights.keys()
    )
    weights = encoder.sanitize(raw_weights) if needs_sanitize else raw_weights
    encoder.load_weights(list(weights.items()), strict=False)
    encoder.eval()
    mx.eval(encoder.parameters())
    return encoder


def main():
    model_id = sys.argv[1] if len(sys.argv) > 1 and sys.argv[1].strip() else "mlx-community/chatterbox-turbo-fp16"
    try:
        import mlx.core as mx

        encoder = load_campplus_encoder(model_id)
        # Warm up Metal kernel on 1s dummy audio so first live identification is ~20ms.
        dummy = mx.zeros((16000,), dtype=mx.float32)
        _ = encoder.inference([dummy])
        mx.eval(_)
        sys.stdout.write(json.dumps({"ready": True, "engine": "campplus-mlx", "dim": 192}) + "\n")
        sys.stdout.flush()
    except Exception as exc:
        sys.stdout.write(json.dumps({"ready": False, "error": str(exc), "trace": traceback.format_exc()}) + "\n")
        sys.stdout.flush()
        sys.exit(1)

    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
            if req.get("cmd") == "ping":
                sys.stdout.write(json.dumps({"ok": True}) + "\n")
                sys.stdout.flush()
                continue
            path = req.get("path", "")
            wav, duration_sec = load_wav_16k(path)
            if len(wav) < 4000:
                sys.stdout.write(
                    json.dumps({"error": "audio too short for speaker identification", "duration_sec": duration_sec}) + "\n"
                )
                sys.stdout.flush()
                continue
            emb = encoder.inference([mx.array(wav)])
            mx.eval(emb)
            vec = np.asarray(emb, dtype=np.float32).reshape(-1)
            norm = float(np.linalg.norm(vec))
            if norm > 1e-8:
                vec = vec / norm
            sys.stdout.write(
                json.dumps(
                    {
                        "embedding": [round(float(x), 6) for x in vec.tolist()],
                        "duration_sec": round(duration_sec, 2),
                        "engine": "campplus-mlx",
                    }
                )
                + "\n"
            )
            sys.stdout.flush()
        except Exception as exc:
            sys.stdout.write(json.dumps({"error": str(exc)}) + "\n")
            sys.stdout.flush()


if __name__ == "__main__":
    main()
