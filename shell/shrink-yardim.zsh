# shrink kabuk yardimcisi
#
# Argumansiz "shrink"  -> dosyayi sorar, hazir komutlari yazar.
# Argumanli  "shrink dosya --to 25mb" -> dogrudan araca gider.
#
# Kurulum:  cp shell/shrink-yardim.zsh ~/.shrink-yardim.zsh
#           echo '[ -f ~/.shrink-yardim.zsh ] && source ~/.shrink-yardim.zsh' >> ~/.zshrc

shrink() {
  emulate -L zsh

  # Arguman verildiyse gercek araci calistir, fonksiyonu atla.
  if (( $# > 0 )); then
    command shrink "$@"
    return $?
  fi

  local f
  print ""
  print "  Videoyu simdi surukleyip birak, sonra Enter'a bas:"
  print -n "  > "
  read -r f

  # Surukle-birak yolu ters bolu ile kacirir, bazen tirnak ve bosluk ekler.
  f=$(printf '%s' "$f" | sed 's/\\ / /g; s/^ *//; s/ *$//; s/^"//; s/"$//; s/^'"'"'//; s/'"'"'$//')

  if [[ -z $f ]]; then
    print "  dosya verilmedi"
    return 1
  fi
  if [[ ! -f $f ]]; then
    print "  dosya bulunamadi: $f"
    return 1
  fi

  print ""
  command shrink "$f" --to 25mb --dry-run 2>&1 | sed -n '2,8p'
  print "  ------------------------------------------------------------"
  print "  Kopyalayip yapistir:"
  print ""
  print "  shrink \"$f\" --for whatsapp"
  print "  shrink \"$f\" --for email"
  print "  shrink \"$f\" --for discord"
  print "  shrink \"$f\" --to 25mb"
  print "  shrink \"$f\" --to 10mb --trim 0:30"
  print ""
  print "  Once denemek icin sonuna --dry-run ekle."
  print ""
}

shrinkyardim() {
  print ""
  print "  shrink                                dosyayi sorar, komutlari yazar"
  print "  shrink video.mp4 --to 25mb            hedef boyut"
  print "  shrink video.mp4 --for whatsapp       hazir hedef"
  print "  shrink video.mp4 --to 5mb --trim 0:30 ilk 30 saniye"
  print "  shrink *.mp4 --to 25mb                klasordeki hepsi"
  print "  shrink video.mp4 --to 25mb --dry-run  sadece plan, kodlama yok"
  print "  shrink video.mp4 --keep-res           cozunurluge dokunma"
  print ""
  print "  Hazir hedefler: whatsapp 16MB | email 18MB | outlook 14MB"
  print "                  discord 10MB  | telegram 2GB | slack 1GB"
  print ""
}
