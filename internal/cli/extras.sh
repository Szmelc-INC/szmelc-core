# Szmelc Core shell extras (sh, dash, bash, zsh). Existing names are kept.
case ":$PATH:" in
  *:@BIN@:*) ;;
  *) PATH=@BIN@:$PATH; export PATH ;;
esac
__szmelc_free() { ! command -v "$1" >/dev/null 2>&1; }
__szmelc_free ll && alias ll='ls -lh'
__szmelc_free la && alias la='ls -lAh'
# These two are directories, which some shells report as commands: ask for the alias.
alias .. >/dev/null 2>&1 || alias ..='cd ..'
alias ... >/dev/null 2>&1 || alias ...='cd ../..'
__szmelc_free path && alias path='printf "%s\n" "$PATH" | tr ":" "\n"'
# mkcd DIR: make a directory and enter it
__szmelc_free mkcd && eval 'mkcd() { mkdir -p -- "$1" && cd -- "$1"; }'
# bak FILE: copy it to FILE.bak-DATE
__szmelc_free bak && eval 'bak() { cp -pR -- "$1" "${1%/}.bak-$(date +%Y%m%d-%H%M%S)"; }'
# unpack FILE: extract any common archive
__szmelc_free unpack && eval 'unpack() {
  case $1 in
    *.tar|*.tar.*|*.tgz|*.tbz2|*.txz) tar -xf "$1" ;;
    *.zip|*.jar) unzip "$1" ;;
    *.gz) gzip -dk "$1" ;;
    *.xz) xz -dk "$1" ;;
    *.zst) zstd -dk "$1" ;;
    *.7z) 7z x "$1" ;;
    *) echo "unpack: unknown archive: $1" >&2; return 1 ;;
  esac
}'
unset -f __szmelc_free
