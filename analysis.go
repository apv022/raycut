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
	Retakes    []Retake `json:",omitempty"`
	Asset      int
	Provider   string
	Silence    []Range
	Candidates []Cue
}

// Optional offline adapters return review candidates only. No executable,
// model path, filter expression or input filename comes from project JSON.
type recognizer interface {
	recognize(Asset, *Analysis)
}
type pocketSphinx struct{ model string }

func (p pocketSphinx) recognize(a Asset, out *Analysis) {
	out.Provider = "ffmpeg-asr"
	detect(a, p.filter(), out)
}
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
	if speech {
		var engine recognizer
		switch os.Getenv("RAYCUT_STT") {
		case "whisper":
			engine = whisperCPP{}
		case "", "sphinx":
			engine = pocketSphinx{os.Getenv("RAYCUT_SPHINX_MODEL")}
		default:
			panic("RAYCUT_STT must be whisper or sphinx")
		}
		engine.recognize(a, &out)
	} else {
		detect(a, "", &out)
	}
	return out
}

func detect(a Asset, extra string, out *Analysis) {
	file := "media/" + a.File
	filter := "aresample=16000,silencedetect=n=-40dB:d=0.35" + extra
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
}

type whisperCPP struct{}

func (whisperCPP) recognize(a Asset, out *Analysis) {
	bin, model := os.Getenv("RAYCUT_WHISPER_BIN"), os.Getenv("RAYCUT_WHISPER_MODEL")
	check(filepath.IsAbs(bin) && filepath.IsAbs(model), "configure absolute RAYCUT_WHISPER_BIN and RAYCUT_WHISPER_MODEL paths")
	regular(bin)
	regular(model)
	out.Provider = "whisper.cpp"
	dir, e := os.MkdirTemp("scratch", "speech-")
	must(e)
	defer os.Remove(dir)
	wav := dir + "/audio.wav"
	prefix := dir + "/draft"
	defer os.Remove(wav)
	defer os.Remove(prefix + ".srt")
	args := append([]string{"-nostdin", "-v", "error"}, input("media/"+a.File, filepath.Ext(a.File))...)
	tool("ffmpeg", append(args, "-t", sec(a.Frames), "-map", "0:a:0", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", wav)...)
	options := []string{"-m", model, "-f", wav, "-t", "4", "-ng", "-osrt", "-of", prefix, "-ml", "72", "-sow"}
	if prompt := os.Getenv("RAYCUT_WHISPER_PROMPT"); prompt != "" {
		check(len(prompt) <= 512, "speech prompt limited to 512 bytes")
		options = append(options, "--prompt", prompt)
	}
	tool(bin, options...)
	raw := strings.TrimSpace(string(read(prefix + ".srt")))
	if raw == "" {
		return
	}
	last := 0
	for _, q := range subtitles(raw) {
		q.In = max(q.In, last)
		q.Out = min(a.Frames, q.Out)
		q.Text = strings.TrimSpace(q.Text)
		if q.In >= q.Out || q.Text == "" {
			continue
		}
		q.Constraint = "Machine draft. Verify wording and timing before use."
		out.Candidates = append(out.Candidates, q)
		last = q.Out
	}
}

// Suggest exact repeated phrases only. Select still requires an explicit cue index.
type Retake struct {
	Text    string
	Indexes []int
}

func retakes(a Asset) []Retake {
	seen := map[string][]int{}
	var results []Retake
	for i, q := range a.Cues {
		words := strings.Fields(strings.ToLower(strings.Trim(q.Text, " .!?,")))
		if len(words) < 3 {
			continue
		}
		key := strings.Join(words, " ")
		seen[key] = append(seen[key], i)
	}
	for i, q := range a.Cues {
		key := strings.Join(strings.Fields(strings.ToLower(strings.Trim(q.Text, " .!?,"))), " ")
		if ids := seen[key]; len(ids) > 1 && ids[0] == i {
			results = append(results, Retake{q.Text, ids})
		}
	}
	return results
}
