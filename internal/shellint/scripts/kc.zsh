# Kooper Console (kc) shell integration for zsh.
#
# kc loads this by itself. To load it in a shell kc didn't start (ssh,
# sudo -s), add to your .zshrc:  [[ -n $KC_NONCE ]] && source <(kc integration zsh)
#
# It tells kc, with escape sequences carrying the tab's secret ($KC_NONCE):
# the folder, each command as it starts, how it ended, and the line being
# typed. And it lets kc put text on the command line (see _kc_request).
[[ -o interactive ]] || return 0
[[ -n "$KC_NONCE" ]] || return 0
(( ${+_kc_loaded} )) && return 0
builtin typeset -g _kc_loaded=1 _kc_running= _kc_lastpwd= _kc_lastbuf= _kc_lastcur=-1

_kc_osc() { builtin print -rn -- $'\e]7766;'"$KC_NONCE;$1"$'\a' }
_kc_b64() { builtin print -rn -- "$1" | command base64 | command tr -d '\n' }

_kc_report_pwd() {
  [[ "$PWD" == "$_kc_lastpwd" ]] && return
  _kc_lastpwd=$PWD
  _kc_osc "cwd;$(_kc_b64 "$PWD")"
}

_kc_precmd() {
  builtin local ret=$?
  if [[ -n "$_kc_running" ]]; then
    _kc_osc "done;$ret"
    _kc_running=
  fi
  _kc_report_pwd
  _kc_osc "prompt;"
  return $ret
}

_kc_preexec() {
  _kc_osc "cmd;$(_kc_b64 "$1")"
  _kc_running=1
}

# The line being typed, on every change: kc offers npm scripts and make
# targets from it. Control characters become spaces, so the text can be
# sent as it is.
_kc_buf() {
  [[ "$BUFFER" == "$_kc_lastbuf" && $CURSOR == $_kc_lastcur ]] && return
  _kc_lastbuf=$BUFFER _kc_lastcur=$CURSOR
  _kc_osc "buf;$CURSOR;${BUFFER//[[:cntrl:]]/ }"
}
_kc_buf_done() {
  _kc_lastbuf= _kc_lastcur=-1
  _kc_osc "buf;0;"
}

# kc writes a request to $KC_DIR/request and sends ESC [ 9919 ~, a key no
# keyboard has, bound to this widget. The first line says what to do:
#   insert  put the rest on the command line
#   cut     remove characters START..END of the command line
#   line    put the rest on the command line, keeping what was typed for
#           the next prompt (kc sends enter after: it's a cd)
_kc_request() {
  builtin local f="$KC_DIR/request"
  [[ -r "$f" ]] || return 0
  builtin local req; req=$(<"$f"); command rm -f -- "$f"
  builtin local action=${req%%$'\n'*} text=${req#*$'\n'}
  # $(<f) drops trailing newlines: with no text, there's no newline left.
  [[ $req == *$'\n'* ]] || text=
  case $action in
    insert)
      BUFFER=$text; CURSOR=${#BUFFER} ;;
    cut)
      builtin local s=${text%% *} e=${text##* }
      BUFFER=${BUFFER[1,s]}${BUFFER[e+1,-1]}; CURSOR=$s ;;
    line)
      [[ -n "$BUFFER" ]] && zle push-line
      BUFFER=$text; CURSOR=${#BUFFER} ;;
  esac
}

builtin autoload -Uz add-zsh-hook add-zle-hook-widget
add-zsh-hook precmd _kc_precmd
add-zsh-hook preexec _kc_preexec
add-zsh-hook chpwd _kc_report_pwd

# The line editor isn't ready while startup files run (kc loads this from
# .zshenv), so its hooks and key are set up at the first prompt.
_kc_deferred() {
  add-zsh-hook -d precmd _kc_deferred
  add-zle-hook-widget line-pre-redraw _kc_buf
  add-zle-hook-widget line-finish _kc_buf_done
  zle -N _kc_request
  builtin local km
  for km in emacs viins vicmd; do
    builtin bindkey -M $km $'\e[9919~' _kc_request
  done
  _kc_osc "hello;zsh;request,buf,cut"
}
add-zsh-hook precmd _kc_deferred
