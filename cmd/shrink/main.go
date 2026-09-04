package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"shrink/core"
)

const (
	dim   = "\033[2m"
	bold  = "\033[1m"
	green = "\033[32m"
	yell  = "\033[33m"
	red   = "\033[31m"
	reset = "\033[0m"
)

var (
	useColor = true
	isTTY    = true
)

// valueFlags, kendisinden sonra bir değer bekleyen bayraklar.
var valueFlags = map[string]bool{"to": true, "for": true, "out": true, "trim": true}

// reorderArgs, bayrakları konumsal argümanların önüne taşır.
func reorderArgs(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(a) > 1 && strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(a, "=") && valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	return append(flags, positional...)
}

func c(code, s string) string {
	if !useColor {
		return s
	}
	return code + s + reset
}

type job struct {
	plan *core.Plan
	out  string
	err  error
	skip string // hata değil, atlama sebebi
}

func main() {
	var (
		to      = flag.String("to", "", "hedef boyut (örn: 25mb)")
		forName = flag.String("for", "", "hazır hedef: "+core.PresetNames())
		outDir  = flag.String("out", "", "çıktı klasörü (varsayılan: kaynağın yanı)")
		trimArg = flag.String("trim", "", "sadece bir bölümü al: 0:30 veya 0:10-1:20")
		yes     = flag.Bool("y", false, "onay sorma")
		dryRun  = flag.Bool("dry-run", false, "sadece planı göster, kodlama")
		keepRes = flag.Bool("keep-res", false, "çözünürlüğü değiştirme")
		quiet   = flag.Bool("quiet", false, "sadece sonucu yaz")
	)
	flag.Usage = usage
	// Go'nun flag paketi ilk konumsal argümanda durur; bu yüzden
	// "shrink video.mp4 --to 25mb" biçimi çalışmaz. Argümanları önce
	// bayraklar öne gelecek şekilde yeniden sıralıyoruz.
	flag.CommandLine.Parse(reorderArgs(os.Args[1:]))

	if st, err := os.Stdout.Stat(); err == nil {
		isTTY = st.Mode()&os.ModeCharDevice != 0
	}
	useColor = isTTY

	files := flag.Args()
	if len(files) == 0 {
		// Argümansız ve terminaldeyse etkileşimli oturum aç. Boru veya
		// betik içinde eski davranış korunur: kullanım metni basılır.
		if isTTY && flag.NFlag() == 0 {
			runInteractive()
			return
		}
		flag.Usage()
		os.Exit(2)
	}

	target, label, err := resolveTarget(*to, *forName)
	if err != nil {
		fail(err)
	}

	opts := core.PlanOptions{KeepResolution: *keepRes}
	if *trimArg != "" {
		if opts.Trim, err = core.ParseTrim(*trimArg); err != nil {
			fail(err)
		}
	}

	jobs := planAll(files, target, opts, *outDir)
	if !*quiet {
		for _, j := range jobs {
			printPlan(j, label)
		}
	}

	failed, todo := 0, 0
	for _, j := range jobs {
		switch {
		case j.err != nil:
			failed++
		case j.plan != nil:
			todo++
		}
	}
	if todo == 0 {
		// Yapacak iş yoksa: sadece atlananlar varsa bu bir hata değil.
		if failed > 0 {
			os.Exit(1)
		}
		return
	}
	if *dryRun {
		return
	}

	if !*yes && !confirm(jobs) {
		fmt.Println(c(dim, "iptal edildi"))
		return
	}
	if runAll(jobs, *quiet) > 0 {
		os.Exit(1)
	}
}

func resolveTarget(to, forName string) (int64, string, error) {
	switch {
	case to != "" && forName != "":
		return 0, "", fmt.Errorf("--to ve --for birlikte kullanılamaz")
	case forName != "":
		v, ok := core.Presets[strings.ToLower(forName)]
		if !ok {
			return 0, "", fmt.Errorf("bilinmeyen hedef %q (seçenekler: %s)", forName, core.PresetNames())
		}
		b, err := core.ParseSize(v)
		return b, strings.ToLower(forName), err
	case to != "":
		b, err := core.ParseSize(to)
		return b, "", err
	default:
		// Varsayılan: en yaygın senaryo. Bayraksız çalışmalı.
		b, err := core.ParseSize(core.Presets["email"])
		return b, "email", err
	}
}

func planAll(files []string, target int64, opt core.PlanOptions, outDir string) []job {
	jobs := make([]job, 0, len(files))
	for _, f := range files {
		info, err := core.Probe(f)
		if err != nil {
			jobs = append(jobs, job{err: err})
			continue
		}
		p, err := core.BuildPlan(info, target, opt)
		if errors.Is(err, core.ErrAlreadySmall) {
			jobs = append(jobs, job{skip: fmt.Sprintf("%s zaten %s -- hedefin altında, dokunulmadı",
				f, core.HumanSize(info.SizeBytes))})
			continue
		}
		if err != nil {
			jobs = append(jobs, job{err: fmt.Errorf("%s: %w", f, err)})
			continue
		}
		jobs = append(jobs, job{plan: p, out: core.OutputPath(f, outDir)})
	}
	return jobs
}

func printPlan(j job, label string) {
	if j.skip != "" {
		fmt.Printf("\n  %s %s\n\n", c(dim, "atlandı:"), j.skip)
		return
	}
	if j.err != nil {
		fmt.Printf("  %s %v\n\n", c(red, "hata:"), j.err)
		return
	}
	p, s := j.plan, j.plan.Source

	target := core.HumanSize(p.TargetBytes)
	if label != "" {
		target += fmt.Sprintf(" (%s)", label)
	}

	fmt.Printf("\n  %s %s | %dx%d | %gfps | %s\n",
		c(bold, s.Path), core.HumanSize(s.SizeBytes),
		s.Width, s.Height, round(s.FPS), core.HumanDuration(s.Duration))
	if p.Trim != nil {
		fmt.Printf("  %s\n", c(dim, fmt.Sprintf("kırpma  %s (%s kodlanacak)",
			p.Trim, core.HumanDuration(p.Duration))))
	}
	fmt.Printf("  hedef  %s\n\n", target)

	audio := "sessiz"
	if p.AudioKbps > 0 {
		ch := "mono"
		if p.AudioChannels >= 2 {
			ch = "stereo"
		}
		audio = fmt.Sprintf("aac %dk %s", p.AudioKbps, ch)
	}
	fmt.Printf("  plan   %dx%d | %gfps | h264 %dk | %s\n",
		p.Width, p.Height, round(p.FPS), p.VideoKbps, audio)

	qc := green
	switch p.Quality {
	case core.QualityPoor:
		qc = yell
	case core.QualityUnusable:
		qc = red
	}
	fmt.Printf("  kalite %s %s %s\n", c(qc, p.Quality.Bars()), p.Quality,
		c(dim, fmt.Sprintf("(bpp %.3f)", p.BPP)))

	if len(p.Notes) > 0 {
		fmt.Printf("  ödün   %s\n", c(yell, strings.Join(p.Notes, " | ")))
	}

	if len(p.Suggestions) > 0 {
		fmt.Printf("\n  %s\n", c(dim, "öneriler:"))
		for _, s := range p.Suggestions {
			fmt.Printf("    %s\n", c(dim, s))
		}
	}
	fmt.Println()
}

// confirm, kalite düşükse varsayılanı "hayır" yapar -- kullanıcıyı kötü
// sonuçtan korumak aracın tasarım ilkelerinden biri.
func confirm(jobs []job) bool {
	risky := false
	for _, j := range jobs {
		if j.plan != nil && j.plan.Quality >= core.QualityPoor {
			risky = true
		}
	}

	prompt, def := "  devam? [E/h] ", true
	if risky {
		prompt, def = "  kalite düşük -- yine de devam? [e/H] ", false
	}
	fmt.Print(prompt)

	line, ok := readLine()
	if !ok {
		return def
	}
	switch strings.ToLower(line) {
	case "e", "evet", "y", "yes":
		return true
	case "":
		return def
	default:
		return false
	}
}

// runAll, işleri sırayla kodlar ve başarısız olan sayısını döner.
func runAll(jobs []job, quiet bool) int {
	failed := 0
	for _, j := range jobs {
		if j.err != nil {
			failed++
			continue
		}
		if j.plan == nil { // atlanan dosya
			continue
		}
		var prog core.Progress
		if !quiet && isTTY { // boru/log içinde ilerleme çubuğu çöp üretir
			prog = func(stage string, f float64) { drawBar(stage, f) }
		}

		res, err := core.Encode(j.plan, j.out, prog)
		if prog != nil {
			fmt.Print("\r\033[K")
		}
		if err != nil {
			fmt.Printf("  %s %s -- %v\n", c(red, "hata:"), j.plan.Source.Path, err)
			failed++
			continue
		}

		saved := 100 - float64(res.SizeBytes)/float64(j.plan.Source.SizeBytes)*100
		note := ""
		if res.Attempts > 1 {
			note = c(dim, fmt.Sprintf("  (%d denemede)", res.Attempts))
		}
		fmt.Printf("  %s %s\n    %s -> %s  %s%s\n",
			c(green, "ok"), j.out,
			core.HumanSize(j.plan.Source.SizeBytes), c(bold, core.HumanSize(res.SizeBytes)),
			c(green, fmt.Sprintf("%%%.0f küçüldü", saved)), note)
	}
	return failed
}

func drawBar(stage string, f float64) {
	const w = 24
	filled := int(f * w)
	fmt.Printf("\r\033[K  [%s%s]  %%%.0f  %s",
		strings.Repeat("=", filled), strings.Repeat(" ", w-filled), f*100, c(dim, "geçiş "+stage))
}

func round(f float64) float64 {
	return float64(int(f*100+0.5)) / 100
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "  %s %v\n", c(red, "hata:"), err)
	os.Exit(2)
}

func usage() {
	fmt.Fprintf(os.Stderr, `shrink -- videoyu tam olarak istediğin boyuta indirir

  shrink video.mp4 --to 25mb
  shrink video.mp4 --for whatsapp
  shrink video.mp4 --to 10mb --trim 0:30
  shrink *.mov --to 10mb --out ./sikistirilmis

Kalite ayarı yok: hedef boyutu söyle, çözünürlük ve bitrate'i shrink seçsin.

Seçenekler:
`)
	flag.PrintDefaults()
}
