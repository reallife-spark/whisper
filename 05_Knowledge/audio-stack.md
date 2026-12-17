# Local audio stack

Installed on 2026-11-26 for Home issue #14. All paths are outside the repo; the repo holds only this contract and the verification record.

## Components

| Component | Install path | Version / model |
| --- | --- | --- |
| `sox`, `libsox-fmt-pulse`, `pulseaudio-utils`, `alsa-utils`, `build-essential`, `cmake` | system via `apt-get` | distribution packages |
| `whisper.cpp` source | `/home/raxxar/opt/whisper.cpp` | shallow clone, `ggml` 1.1.0 |
| `whisper-cli` | `/home/raxxar/.local/bin/whisper-cli` → `/home/raxxar/opt/whisper.cpp/build/bin/whisper-cli` | built with `cmake -DCMAKE_BUILD_TYPE=Release -DWHISPER_BUILD_TESTS=OFF` |
| Whisper model | `/home/raxxar/.local/share/whisper-cpp/ggml-large-v3-turbo-q5_0.bin` | 574041195 bytes |
| Piper | `/home/raxxar/.local/bin/piper` → `/home/raxxar/opt/piper-venv/bin/piper` | `piper-tts` 1.8.0 in a Python 3.14 venv |
| Piper voice | `/home/raxxar/.local/share/piper-voices/en_US-ryan-high.onnx(.json)` | 116 MiB English voice |

Reinstall the Python side with `python3 -m venv /home/raxxar/opt/piper-venv && /home/raxxar/opt/piper-venv/bin/pip install piper-tts`. The Whisper model download was resumed with `curl -fL -C -`; a plain curl had stopped short of the full size.

## Verification performed

- `whisper-cli -h` prints usage and lists supported audio formats.
- `piper --help` prints usage. Piper logs a non-fatal ONNX Runtime warning about `/sys/class/accel/accel0`.
- Offline round trip: `printf 'Voice bridge smoke test.\n' | piper -m .../en_US-ryan-high.onnx -f /tmp/opencode/whisper-smoke.wav` produced a 71 KiB WAV.
- `whisper-cli -m .../ggml-large-v3-turbo-q5_0.bin -f /tmp/opencode/whisper-smoke.wav -t 4 --no-prints` transcribed it as `Voice bridge smoke test.` This proves TTS and STT work end to end without hardware.

## Hardware gap

Device capture and playback remain unverified:

```
sox -d -n trim 0 2   -> sox FAIL sox_ng: sorry, there is no default audio device configured
pactl info           -> Connection failure: Connection refused
aplay -l             -> aplay: device_list:279: no soundcards found...
/dev/snd             -> seq, timer only
```

Do not claim live microphone input, speaker output, PulseAudio routing, or the plugin's `ctrl+r` binding until these checks pass on a machine with devices. The offline smoke test does not substitute for device validation.
