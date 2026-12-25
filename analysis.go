package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Range struct{ In, Out int }
type Analysis struct {
	Asset      int
	Provider   string
	Silence    []Range
	Candidates []Cue
}

// Optional offline adapters return review candidates only. No executable,
// model path, filter expression or input filename comes from project JSON.
type recognizer interface {
	filter() string
	name() string
}
type pocketSphinx struct{ model string }

func (p pocketSphinx) name() string { return "ffmpeg-asr" }
func (p pocketSphinx) filter() string {
	m := p.model
	check(filepath.IsAbs(m) && regexp.MustCompile(`^/[A-Za-z0-9_./-]+$`).MatchString(m) && filepath.Clean(m) == m, "set RAYCUT_SPHINX_MODEL to an absolute model directory without spaces")
	dir(m + "/en-us")
	regular(m + "/cmudict-en-us.dict")
	regular(m + "/en-us.lm.bin")
	return fmt.Sprintf(",asr=hmm=%s/en-us:dict=%s/cmudict-en-us.dict:lm=%s/en-us.lm.bin", m, m, m)
}

func analyze(p Project, index int, speech bool) Analysis {
	check(index >= 0 && index < len(p.Assets) && p.Assets[index].Audio, "choose an asset with sound")
	a := p.Assets[index]
	check(a.Frames <= maxFrames, "analyze sources up to one hour")
	file := "media/" + a.File
	regular(file)
	verify(file)
	out := Analysis{Asset: index, Provider: "silencedetect"}
	filter := "aresample=16000,silencedetect=n=-40dB:d=0.35"
	if speech {
		var adapter recognizer = pocketSphinx{os.Getenv("RAYCUT_SPHINX_MODEL")}
		filter += adapter.filter()
		out.Provider = adapter.name()
	}
	args := append([]string{"-v", "error", "-nostdin"}, input(file, filepath.Ext(file))...)
	metadata := tool("ffmpeg", append(args, "-vn", "-af", filter+",ametadata=mode=print:file=-", "-f", "null", "-")...)
	frame := func(s string) int {
		v, e := strconv.ParseFloat(strings.TrimSpace(s), 64)
		must(e)
		return min(a.Frames, max(0, int(math.Round(v*fps))))
	}
	start, at, silent := 0, 0, -1
	for _, line := range strings.Split(string(metadata), "\n") {
		if _, s, ok := strings.Cut(line, "pts_time:"); ok {
			at = frame(s)
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		switch key {
		case "lavfi.silence_start":
			silent = frame(value)
		case "lavfi.silence_end":
			if silent >= 0 {
				start = frame(value)
				out.Silence = append(out.Silence, Range{silent, start})
				silent = -1
			}
		case "lavfi.asr.text":
			end := at
			if silent > start {
				end = silent
			}
			if end > start && strings.TrimSpace(value) != "" {
				out.Candidates = append(out.Candidates, Cue{In: start, Out: end, Text: value, Constraint: "Machine draft. Verify wording and timing before use."})
				start = end
			}
		}
	}
	if silent >= 0 {
		out.Silence = append(out.Silence, Range{silent, a.Frames})
	}
	return out
}
