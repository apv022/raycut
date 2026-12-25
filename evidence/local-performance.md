# Local speech and preview checks

Measured in a Linux Cloud workspace with five available CPUs, Go 1.24.6, FFmpeg
7.1.5 and Chromium 156. Synthetic inputs only. These are small examples, not
estimates for camera footage, human speakers, other languages or other hardware.

## Speech

`python tests/speech.py` uses espeakng-loader 0.2.4 with the en-us voice.
Set the local engine paths from the README. The script generates 15.82 seconds
of audio, imports it, then measures three full CLI runs per provider without
a vocabulary prompt. Word error rate is edit distance divided by the 36 reference
words after lowercasing and splitting on non-alphanumeric characters.

| Engine | Seconds | Median | Word errors |
| --- | --- | --- | --- |
| FFmpeg asr, PocketSphinx English model from 5.1.1 | 5.784, 5.399, 6.470 | 5.784 | 35/36 (97.2%) |
| whisper.cpp v1.7.6, ggml-tiny.en.bin, CPU | 2.252, 2.025, 2.004 | 2.025 | 4/36 (11.1%) |

Reference text

> Today we are editing a short video about the city. Open RayCut and check the audio before you render. APV uses FFmpeg and Whisper for local production. Save the project and review the captions before export.

Whisper result

> Today we are editing a short video about the city. Open Breakout and check the audio before you render. Maybe use an FFmpeg and whisper for local production. Save the project and review the captions before export.

PocketSphinx result

> we already are short to do an autopsy be oh and rico and to the old the old or younger the real sit at a new and our local dogs to the product and when you look at that formats or

`node tests/speech.mjs /path/to/synthetic-speech.wav` exercises the [draft editor](speech.png).
It checks that transcription leaves the cut alone, editing and saving changes the
CLI result and Undo restores the original revision. Use an audible English fixture
that produces at least one recognized phrase.

## Proxies

`python tests/proxy.py` generates an eight-second 1920×1080 test pattern and tone,
then places four consecutive two-second clips on one track. Each timed preview
decodes, composites and writes a new 640×360 MP4. Both runs verify the original
media hash. The proxy run also verifies the proxy file.

| Preview input | Seconds | Median |
| --- | --- | --- |
| Original | 1.820, 1.598, 1.850 | 1.820 |
| Proxy | 0.652, 0.812, 0.674 | 0.674 |

Creating the 464,776-byte proxy took 1.123 seconds including job polling.
The warm preview took 63% less time. The first preview including generation
cost about the same as working directly from the original. The test checks
preview dimensions, frame count, audio duration, sampled image similarity,
matching decoded master samples, quota exhaustion, cancellation, retry, reuse,
trim, corruption, symlink refusal, relink and clearing the cache.
`node tests/proxy.mjs` exercises the [browser controls](proxy.png).
