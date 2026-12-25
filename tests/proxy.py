"""Local synthetic proxy benchmark and integrity checks."""
import json
import os
import statistics
import subprocess as sp
import tempfile
import time
from pathlib import Path

with tempfile.TemporaryDirectory() as home:
    project = Path(home)/'Proxy'
    def run(*args, fail=False):
        result = sp.run([os.getenv('RAYCUT','./raycut'),project,*args],capture_output=True,
                        env=dict(os.environ,HOME=home))
        data = json.loads(result.stdout)
        assert bool(result.returncode)==fail, data.get('Error')
        return data
    def op(name,**fields):
        return run('edit',json.dumps(dict(Op=name,API=1,Revision=revision,**fields)))
    def wait(job):
        for _ in range(900):
            j=run('job',job['ID'])['Job']
            if j['State'] not in ('running','queued'):
                assert not j['Error'],j
                return j
            time.sleep(.1)
        raise TimeoutError()
    def bench(cached):
        elapsed=[]
        for _ in range(3):
            start=time.perf_counter()
            preview=run('preview')
            elapsed.append(time.perf_counter()-start)
            assert bool(preview.get('ProxyAssets'))==cached
        print('cached', cached,'median',round(statistics.median(elapsed),3),elapsed,flush=True)
        return preview['Output']
    def frame(path):
        return sp.check_output(['ffmpeg','-v','error','-ss','0.5','-i',path,'-frames:v','1','-vf','scale=64:36','-f','rawvideo','-pix_fmt','rgb24','-'])
    run('init')
    original=Path(home)/'screen.mp4'
    sp.check_call(['ffmpeg','-v','error','-f','lavfi','-i','testsrc2=size=1920x1080:rate=25:duration=8',
                   '-f','lavfi','-i','sine=frequency=440:duration=8','-c:v','libx264','-threads','3','-preset','veryfast','-c:a','aac',original])
    revision=run('import',original)['Revision']
    for i in range(4):
        revision=op('insert',Track='v1',Clip=dict(Asset=0,In=i*50,Start=i*50,Frames=50,Gain=1))['Revision']
    master=run('export')['Output']
    reference=bench(False)
    # A sparse file exercises the byte budget without consuming disk space.
    full=project/'scratch'/('proxy-v1-'+'1'*64+'-'+'2'*64+'.mp4')
    with full.open('wb') as f:
        f.truncate(512<<20)
    j=op('proxy')['Job']
    for _ in range(100):
        exhausted=run('job',j['ID'])['Job']
        if exhausted['State']=='failed': break
        time.sleep(.1)
    assert 'insufficient cache' in exhausted['Error']
    op('clearproxies')
    j=op('proxy')['Job']
    run('cancel',j['ID'])
    assert wait(j)['State']=='cancelled'
    assert not list((project/'scratch').glob('*proxy*.mp4'))
    start=time.perf_counter()
    j=wait(op('retry',Name=j['ID'])['Job'])
    print('encode seconds',round(time.perf_counter()-start,3),j['Proxy'],flush=True)
    assert not j['Proxy']['Cached']
    assert wait(op('proxy')['Job'])['Proxy']['Cached']
    path=next((project/'scratch').glob('proxy-*.mp4'))
    cached=bench(True)
    assert sum(abs(i-j) for i,j in zip(frame(reference),frame(cached)))/(64*36*3)<10
    assert frame(master)==frame(run('export')['Output'])
    for movie in (cached,path):
        streams=json.loads(sp.check_output(['ffprobe','-v','error','-show_streams','-of','json',movie]))['streams']
        assert streams[0]['width']==640 and streams[0]['height']==360 and int(streams[0]['nb_frames'])==200
        assert streams[1]['codec_type']=='audio' and abs(float(streams[1]['duration'])-8)<.05
    assert run('inspect')['Revision']==revision
    revision=op('trim',Track='v1',Index=3,Clip=dict(In=160,Frames=40))['Revision']
    assert run('preview')['ProxyAssets']==[0]
    path.write_bytes(b'damaged')
    assert not run('preview').get('ProxyAssets')
    path.unlink()
    path.symlink_to(original)
    assert not run('preview').get('ProxyAssets')
    op('clearproxies')
    assert path.is_symlink()
    path.unlink()
    wait(op('proxy')['Job'])
    other=Path(home)/'replacement.mp4'
    sp.check_call(['ffmpeg','-v','error','-i',original,'-c','copy','-metadata','comment=changed',other])
    revision=run('relink','0',other)['Revision']
    assert not run('preview').get('ProxyAssets')
    op('clearproxies')
    assert not list((project/'scratch').glob('*proxy*.mp4'))
    print('PASS cancel/retry, reuse, preview fidelity, original export, corruption, symlink, relink and purge')
