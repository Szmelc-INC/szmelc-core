# Szmelc Core shell extras (fish). Existing names are kept.
contains -- @BIN@ $PATH; or set -gx PATH @BIN@ $PATH
type -q ll; or alias ll='ls -lh'
type -q la; or alias la='ls -lAh'
type -q mkcd; or function mkcd --description 'Make a directory and enter it'
    mkdir -p -- $argv[1]; and cd -- $argv[1]
end
type -q bak; or function bak --description 'Copy a file to FILE.bak-DATE'
    cp -pR -- $argv[1] (string trim -r -c / -- $argv[1]).bak-(date +%Y%m%d-%H%M%S)
end
