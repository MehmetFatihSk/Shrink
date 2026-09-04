package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"shrink/core"
)

// stdin tek yerden okunur: her çağrıda yeni bufio.Reader açmak, önceki
// çağrının tamponunda kalan baytları kaybettirir.
var stdin = bufio.NewReader(os.Stdin)

func readLine() (string, bool) {
	line, err := stdin.ReadString('\n')
	if err != nil && line == "" {
		return "", false
	}
	return strings.TrimSpace(line), true
}

// runInteractive, argümansız çalıştırıldığında açılan oturum.
// Kullanıcı dosyayı sürükleyip bırakır, hedefi menüden seçer.
func runInteractive() {
	fmt.Printf("\n  %s %s\n", c(bold, "shrink"),
		c(dim, "-- videoyu tam olarak istediğin boyuta indirir"))

	for {
		path, ok := askFile()
		if !ok {
			fmt.Printf("\n  %s\n\n", c(dim, "çıkıldı"))
			return
		}

		info, err := core.Probe(path)
		if err != nil {
			fmt.Printf("\n  %s %v\n", c(red, "hata:"), err)
			continue
		}
		fmt.Printf("\n  %s %s | %dx%d | %gfps | %s\n",
			c(bold, filepath.Base(info.Path)), core.HumanSize(info.SizeBytes),
			info.Width, info.Height, round(info.FPS), core.HumanDuration(info.Duration))

		target, label, ok := askTarget()
		if !ok {
			continue
		}

		plan, err := core.BuildPlan(info, target, core.PlanOptions{})
		switch {
		case errors.Is(err, core.ErrAlreadySmall):
			fmt.Printf("\n  %s dosya zaten %s, hedefin altında -- yapılacak bir şey yok\n",
				c(dim, "atlandı:"), core.HumanSize(info.SizeBytes))
			if !askAgain() {
				return
			}
			continue
		case err != nil:
			fmt.Printf("\n  %s %v\n", c(red, "hata:"), err)
			if !askAgain() {
				return
			}
			continue
		}

		j := job{plan: plan, out: core.OutputPath(path, "")}
		printPlan(j, label)
		if !confirm([]job{j}) {
			fmt.Printf("  %s\n", c(dim, "iptal edildi"))
		} else {
			runAll([]job{j}, false)
		}

		if !askAgain() {
			return
		}
	}
}

// askFile, dosyayı sürükle-bırak ile alır. Boş satır veya "q" çıkar.
func askFile() (string, bool) {
	for {
		fmt.Printf("\n  %s\n  %s ", c(dim, "Videoyu buraya sürükleyip bırak, Enter'a bas:"),
			c(dim, ">"))

		line, ok := readLine()
		if !ok {
			return "", false
		}
		switch strings.ToLower(line) {
		case "", "q", "cikis", "çıkış", "exit":
			return "", false
		}

		path := cleanPath(line)
		st, err := os.Stat(path)
		if err != nil {
			fmt.Printf("  %s dosya bulunamadı: %s\n", c(red, "hata:"), path)
			continue
		}
		if st.IsDir() {
			fmt.Printf("  %s bu bir klasör, video dosyası sürükle\n", c(red, "hata:"))
			continue
		}
		return path, true
	}
}

// cleanPath, sürükle-bırakın eklediği kaçış karakterlerini ve tırnakları
// temizler; "~" ile başlayan yolu ev dizinine çevirir.
func cleanPath(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 1 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		s = s[1 : len(s)-1]
	}
	// Finder sürükleme boşluk, parantez ve tırnakları ters bölü ile kaçırır.
	for _, ch := range []string{` `, `(`, `)`, `'`, `"`, `&`, `;`, `[`, `]`} {
		s = strings.ReplaceAll(s, `\`+ch, ch)
	}
	s = strings.TrimSpace(s)
	if s == "~" || strings.HasPrefix(s, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			s = filepath.Join(home, strings.TrimPrefix(s, "~"))
		}
	}
	return s
}

// askTarget, hedef boyutu menüden veya elle alır.
func askTarget() (int64, string, bool) {
	type option struct{ key, name, preset string }
	options := []option{
		{"1", "WhatsApp", "whatsapp"},
		{"2", "E-posta", "email"},
		{"3", "Discord", "discord"},
		{"4", "Telegram", "telegram"},
	}

	fmt.Printf("\n  %s\n", c(dim, "Hedef boyut:"))
	for _, o := range options {
		size, _ := core.ParseSize(core.Presets[o.preset])
		fmt.Printf("    %s) %-10s %s\n", o.key, o.name, core.HumanSize(size))
	}
	fmt.Printf("    5) %s\n", "Kendim yazayım")
	fmt.Printf("  %s ", c(dim, "Seçim [1-5]:"))

	line, ok := readLine()
	if !ok {
		return 0, "", false
	}
	for _, o := range options {
		if line == o.key {
			b, err := core.ParseSize(core.Presets[o.preset])
			return b, o.preset, err == nil
		}
	}
	if line != "5" {
		fmt.Printf("  %s geçersiz seçim\n", c(red, "hata:"))
		return 0, "", false
	}

	fmt.Printf("  %s ", c(dim, "Hedef boyut (örn: 25mb):"))
	line, ok = readLine()
	if !ok {
		return 0, "", false
	}
	b, err := core.ParseSize(line)
	if err != nil {
		fmt.Printf("  %s %v\n", c(red, "hata:"), err)
		return 0, "", false
	}
	return b, "", true
}

// askAgain, oturumu sürdürmek isteyip istemediğini sorar.
func askAgain() bool {
	fmt.Printf("\n  %s ", c(dim, "Başka bir video? [e/H]"))
	line, ok := readLine()
	if !ok {
		return false
	}
	switch strings.ToLower(line) {
	case "e", "evet", "y", "yes":
		return true
	}
	fmt.Println()
	return false
}
