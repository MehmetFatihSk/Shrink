package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// ErrNoFFmpeg, ffmpeg veya ffprobe PATH'te bulunamadığında döner.
var ErrNoFFmpeg = errors.New("ffmpeg bulunamadı")

// MediaInfo, kaynak dosyadan okunan ve planlama için gereken bilgiler.
//
// Width ve Height GÖRÜNEN boyutlardır, saklanan değil. Telefon videoları
// çoğunlukla yatay kaydedilip döndürme metadata'sı taşır; ffmpeg çözerken
// bunu otomatik uygular, dolayısıyla planlama da görünen boyuta yapılmalı.
type MediaInfo struct {
	Path       string
	SizeBytes  int64
	Duration   float64 // saniye
	Width      int
	Height     int
	Rotation   int // 0, 90, 180, 270
	FPS        float64
	VideoCodec string
	HasAudio   bool
	AudioCodec string
	Channels   int
}

type ffprobeOutput struct {
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
	Streams []struct {
		CodecType    string `json:"codec_type"`
		CodecName    string `json:"codec_name"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		RFrameRate   string `json:"r_frame_rate"`
		AvgFrameRate string `json:"avg_frame_rate"`
		Channels     int    `json:"channels"`
		Duration     string `json:"duration"`
		Tags         struct {
			Rotate string `json:"rotate"`
		} `json:"tags"`
		SideDataList []struct {
			Rotation float64 `json:"rotation"`
		} `json:"side_data_list"`
	} `json:"streams"`
}

// Probe, ffprobe ile dosyayı inceler.
func Probe(path string) (*MediaInfo, error) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return nil, ErrNoFFmpeg
	}
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("dosya bulunamadı: %s", path)
		}
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s bir klasör", path)
	}

	out, err := exec.Command("ffprobe", "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams", path).Output()
	if err != nil {
		return nil, fmt.Errorf("%s okunamadı (desteklenmeyen dosya olabilir)", path)
	}

	var p ffprobeOutput
	if err := json.Unmarshal(out, &p); err != nil {
		return nil, err
	}

	info := &MediaInfo{Path: path, SizeBytes: st.Size()}
	info.Duration, _ = strconv.ParseFloat(p.Format.Duration, 64)

	for _, s := range p.Streams {
		switch s.CodecType {
		case "video":
			if info.Width != 0 {
				continue
			}
			info.Width, info.Height = s.Width, s.Height
			info.VideoCodec = s.CodecName

			// Döndürme metadata'sı varsa görünen boyuta çevir. Aksi halde
			// dikey çekilmiş telefon videosu yatay sanılır, çıktı hem yanlış
			// yönde hem de en-boy oranı bozuk çıkar.
			rot := 0.0
			for _, sd := range s.SideDataList {
				if sd.Rotation != 0 {
					rot = sd.Rotation
				}
			}
			if rot == 0 && s.Tags.Rotate != "" {
				rot, _ = strconv.ParseFloat(s.Tags.Rotate, 64)
			}
			info.Rotation = ((int(rot) % 360) + 360) % 360
			if info.Rotation == 90 || info.Rotation == 270 {
				info.Width, info.Height = s.Height, s.Width
			}
			if info.FPS = parseRate(s.AvgFrameRate); info.FPS <= 0 {
				info.FPS = parseRate(s.RFrameRate)
			}
			if info.Duration <= 0 {
				info.Duration, _ = strconv.ParseFloat(s.Duration, 64)
			}
		case "audio":
			if info.HasAudio {
				continue
			}
			info.HasAudio = true
			info.AudioCodec = s.CodecName
			info.Channels = s.Channels
		}
	}

	switch {
	case info.Width == 0 || info.Height == 0:
		return nil, fmt.Errorf("%s: video akışı yok", path)
	case info.Duration <= 0:
		return nil, fmt.Errorf("%s: süre okunamadı", path)
	case info.FPS <= 0:
		info.FPS = 30 // bozuk metadata; makul varsayılan
	}
	return info, nil
}

// parseRate, ffprobe'un "30000/1001" biçimindeki kesirli fps değerini çözer.
func parseRate(r string) float64 {
	num, den, ok := strings.Cut(r, "/")
	if !ok {
		f, _ := strconv.ParseFloat(r, 64)
		return f
	}
	n, _ := strconv.ParseFloat(num, 64)
	d, _ := strconv.ParseFloat(den, 64)
	if d == 0 {
		return 0
	}
	return n / d
}
