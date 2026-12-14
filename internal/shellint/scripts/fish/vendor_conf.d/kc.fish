# Kooper Console (kc) shell integration for fish.
#
# kc loads this by itself (through XDG_DATA_DIRS). To load it in a shell kc
# didn't start, add to config.fish:  set -q KC_NONCE; and kc integration fish | source
status is-interactive; or exit 0
set -q KC_NONCE; or exit 0
set -q _kc_loaded; and exit 0
set -g _kc_loaded 1

# Put XDG_DATA_DIRS back as it was before kc added its folder.
if set -q KC_XDG_DATA_DIRS
    if test -n "$KC_XDG_DATA_DIRS"
        set -gx XDG_DATA_DIRS $KC_XDG_DATA_DIRS
    else
        set -e XDG_DATA_DIRS
    end
    set -e KC_XDG_DATA_DIRS
end

function _kc_osc
    printf '\e]7766;%s;%s\a' $KC_NONCE $argv[1]
end

function _kc_b64
    printf '%s' $argv[1] | command base64 | command tr -d '\n'
end

set -g _kc_lastpwd ''
function _kc_prompt --on-event fish_prompt
    if test "$PWD" != "$_kc_lastpwd"
        set -g _kc_lastpwd $PWD
        _kc_osc "cwd;"(_kc_b64 $PWD)
    end
    _kc_osc "prompt;"
end

function _kc_preexec --on-event fish_preexec
    _kc_osc "cmd;"(_kc_b64 "$argv[1]")
end

function _kc_postexec --on-event fish_postexec
    _kc_osc "done;$status"
end

function _kc_request
    set -l f $KC_DIR/request
    test -r $f; or return 0
    set -l req (cat $f | string collect)
    rm -f $f
    set -l parts (string split -m 1 \n -- $req)
    set -l text ''
    set -q parts[2]; and set text $parts[2]
    switch $parts[1]
        case insert
            commandline -r -- $text
            commandline -C (string length -- $text)
        case cut
            set -l se (string split ' ' -- $text)
            set -l b (commandline)
            commandline -r -- (string sub -l $se[1] -- $b)(string sub -s (math $se[2] + 1) -- $b)
            commandline -C $se[1]
        case line
            commandline -r -- $text
    end
    commandline -f repaint
end

bind \e\[9919~ _kc_request
bind -M insert \e\[9919~ _kc_request 2>/dev/null

_kc_osc "hello;fish;request,cut"
