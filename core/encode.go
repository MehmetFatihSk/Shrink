package core

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// maxAttempts, hedef boyut tutmazsa bitrate düzeltilip kaç kez yeniden
// denenecek. Pratikte ilk deneme tutar; bu döngü garantiyi sağlayan kısım.
const maxAttempts = 3

// Progress, kodlama ilerlemesini bildirir. stage: "1/2", "2/2" gibi.
type Progress func(stage string, fraction float64)

type Result struct {
	OutputPath string
	SizeBytes  int64
	Attempts   int
	FinalKbps  int
}

// Encode, planı iki geçişli olarak uygular ve çıktı boyutunu doğrular.
// Hedefin üstünde kalırsa bitrate'i orantılı düşürüp yeniden kodlar.
func Encode(p *Plan, outPath string, prog Progress) (*Result, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, ErrNoFFmpeg
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return nil, err
	}

	logDir, err := os.MkdirTemp("", "shrink-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(logDir)
	passlog := filepath.Join(logDir, "pass")

	kbps := p.VideoKbps
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		for pass := 1; pass <= 2; pass++ {
			stage := fmt.Sprintf("%d/2", pass)
			if attempt > 1 {
				stage = fmt.Sprintf("%d/2 (deneme %d)", pass, attempt)
			}
			if err := runPass(p, kbps, pass, passlog, outPath, stage, prog); err != nil {
				return nil, err
			}
		}

		st, err := os.Stat(outPath)
		if err != nil {
			return nil, err
		}
		if st.Size() <= p.TargetBytes {
			return &Result{outPath, st.Size(), attempt, kbps}, nil
		}

		// Hedefi aştı: bitrate'i gerçekleşen/hedef oranıyla düzelt.
		// %3 pay bırakılıyor, aksi halde sınırda yine aşabiliyor.
		corrected := int(float64(kbps) * float64(p.TargetBytes) / float64(st.Size()) * 0.97)
		if corrected < minVideoKbps || attempt == maxAttempts {
			// Hedefin üstünde dosya bırakmıyoruz. Aracın tek vaadi boyutun
			// aşılmaması; yarım kalan çıktıyı diskte bırakmak kullanıcıya
			// "oldu" izlenimi verir ve o vaadi sessizce bozar.
			os.Remove(outPath)
			return nil, fmt.Errorf("hedef tutturulamadı: en iyi deneme %s, hedef %s -- çıktı yazılmadı, daha büyük bir hedef dene",
				HumanSize(st.Size()), HumanSize(p.TargetBytes))
		}
		kbps = corrected
	}
	return nil, fmt.Errorf("beklenmeyen durum")
}

func runPass(p *Plan, kbps, pass int, passlog, outPath, stage string, prog Progress) error {
	args := []string{"-y"}
	// -ss girdiden önce: ffmpeg hedef noktaya hızlı atlar, yeniden
	// kodlama zaten yapıldığı için kare hassasiyeti korunur.
	if p.Start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(p.Start, 'f', 3, 64))
	}
	args = append(args, "-i", p.Source.Path)
	if p.Duration > 0 && p.Duration < p.Source.Duration {
		args = append(args, "-t", strconv.FormatFloat(p.Duration, 'f', 3, 64))
	}

	args = append(args,
		"-c:v", "libx264",
		"-b:v", fmt.Sprintf("%dk", kbps),
		"-vf", fmt.Sprintf("scale=%d:%d,fps=%g", p.Width, p.Height, p.FPS),
		"-preset", "medium",
		"-pass", strconv.Itoa(pass),
		"-passlogfile", passlog,
		"-progress", "pipe:1", "-nostats", "-v", "error",
	)

	if pass == 1 {
		args = append(args, "-an", "-f", "null", os.DevNull)
	} else {
		if p.AudioKbps > 0 {
			args = append(args, "-c:a", "aac",
				"-b:a", fmt.Sprintf("%dk", p.AudioKbps),
				"-ac", strconv.Itoa(p.AudioChannels))
		} else {
			args = append(args, "-an")
		}
		args = append(args, "-movflags", "+faststart", outPath)
	}

	cmd := exec.Command("ffmpeg", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return err
	}

	totalUs := p.Duration * 1e6
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		v, ok := strings.CutPrefix(sc.Text(), "out_time_us=")
		if !ok || prog == nil || totalUs <= 0 {
			continue
		}
		if us, err := strconv.ParseFloat(v, 64); err == nil {
			prog(stage, math.Min(us/totalUs, 1))
		}
	}

	if err := cmd.Wait(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("ffmpeg: %s", msg)
	}
	return nil
}

// OutputPath, kaynak dosya için varsayılan çıktı yolunu üretir.
func OutputPath(srcPath, outDir string) string {
	base := filepath.Base(srcPath)
	name := strings.TrimSuffix(base, filepath.Ext(base)) + "-shrunk.mp4"
	if outDir == "" {
		outDir = filepath.Dir(srcPath)
	}
	return filepath.Join(outDir, name)
}
