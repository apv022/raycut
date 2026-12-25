"""Optional offline benchmark. Requires espeakng-loader and configured engines."""
import ctypes as c
import json
import os
from pathlib import Path
import re
import statistics
import subprocess
import tempfile
import time
import wave
import espeakng_loader as es

lines = [
    'Today we are editing a short video about the city.',
    'Open RayCut and check the audio before you render.',
    'APV uses FFmpeg and Whisper for local production.',
    'Save the project and review the captions before export.',
]
lib = es.load_library()
rate = lib.espeak_Initialize(2, 0, str(Path(es.get_data_path()).parent).encode(), 0)
assert rate > 0 and lib.espeak_SetVoiceByName(b'en-us') == 0

@c.CFUNCTYPE(c.c_int, c.c_void_p, c.c_int, c.c_void_p)
def samples(ptr, n, events):
    if ptr:
        stream.writeframes(c.string_at(ptr, 2*n))
    return 0

def words(text):
    return re.findall('[a-z0-9]+', text.lower())

def distance(a, b):
    prev = list(range(len(b)+1))
    for i, x in enumerate(a, 1):
        row = [i]
        for j, y in enumerate(b, 1):
            row.append(min(row[-1]+1, prev[j]+1, prev[j-1]+(x != y)))
        prev = row
    return prev[-1]

with tempfile.TemporaryDirectory() as home:
    project = Path(home)/'Speech'
    wav = Path(home)/'voice.wav'
    with wave.open(str(wav), 'wb') as stream:
        stream.setparams((1, 2, rate, 0, 'NONE', ''))
        lib.espeak_SetSynthCallback(samples)
        for line in lines:
            data = line.encode()
            assert lib.espeak_Synth(data, len(data)+1, 0, 1, 0, 0, None, None) == 0
            stream.writeframes(bytes(2*rate))
        print('seconds', round(stream.getnframes()/rate, 2))

    def run(*args, engine='sphinx'):
        output = subprocess.check_output([os.getenv('RAYCUT','./raycut'), project, *args],
            env=dict(os.environ, HOME=home, RAYCUT_STT=engine, RAYCUT_WHISPER_PROMPT=''))
        return json.loads(output)

    run('init')
    base = run('import', wav)['Revision']
    reference = words(' '.join(lines))
    print('reference', ' '.join(reference))
    for engine in ('sphinx','whisper'):
        times = []
        for _ in range(3):
            before = time.perf_counter()
            result = run('transcribe','0', engine=engine)
            times.append(time.perf_counter()-before)
            assert result['Revision'] == base
            cues = result['Analysis']['Candidates'] or []
            assert all(0 <= x['In'] < x['Out'] <= result['Project']['Assets'][0]['Frames'] for x in cues)
        text = ' '.join(c['Text'] for c in cues)
        errors = distance(reference, words(text))
        print(engine, text)
        print(f'{errors}/{len(reference)} WER {errors/len(reference):.1%}, median {statistics.median(times):.3f}s', times)
    assert run('inspect')['Revision'] == base
