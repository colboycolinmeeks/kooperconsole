# Kooper Console (kc) shell integration for bash.
#
# kc loads this by itself. To load it in a shell kc didn't start (ssh,
# sudo -s), add to your .bashrc:  [[ -n $KC_NONCE ]] && source <(kc integration bash)
#
# It tells kc, with escape sequences carrying the tab's secret ($KC_NONCE):
# the folder, each command as it starts and how it ended. With bash 4 or
# later it also lets kc put text on the command line (see _kc_request).
# bash can't say what's being typed, so a mark at the end of the prompt
# tells kc where on the screen to read it (see _kc_prompt_end).
[[ $- == *i* ]] || return 0
[[ -n "$KC_NONCE" ]] || return 0
[[ -n "$_kc_loaded" ]] && return 0
_kc_loaded=1
_kc_running=
_kc_lastpwd=
_kc_atprompt=
_kc_lasthist=

_kc_osc() { builtin printf '\e]7766;%s;%s\a' "$KC_NONCE" "$1"; }
_kc_b64() { builtin printf '%s' "$1" | command base64 | command tr -d '\n'; }

_kc_precmd() {
  local ret=$?
  _kc_atprompt=
  if [[ -n "$_kc_running" ]]; then
    _kc_osc "done;$ret"
    _kc_running=
  fi
  if [[ "$PWD" != "$_kc_lastpwd" ]]; then
    _kc_lastpwd=$PWD
    _kc_osc "cwd;$(_kc_b64 "$PWD")"
  fi
  _kc_osc "prompt;"
  return $ret
}

# Runs after the rest of PROMPT_COMMAND, which may set PS1 anew each time:
# puts the mark (back) at the end of PS1. Only now is bash at the prompt:
# what the rest of PROMPT_COMMAND ran wasn't typed.
_kc_mark='\[\e]7766;'"$KC_NONCE"';input;\a\]'
_kc_prompt_end() {
  local ret=$?
  PS1=${PS1//"$_kc_mark"/}$_kc_mark
  _kc_atprompt=1
  return $ret
}

# The DEBUG trap runs before every simple command; only the first one after
# a prompt is the start of what you typed.
_kc_preexec() {
  [[ -n "$COMP_LINE" || -z "$_kc_atprompt" ]] && return
  # Nor the bind -x that runs _kc_request: a $(...) run there (as below)
  # spoils the line bash then runs (bash 5.2 runs `git add .` as `git`).
  [[ "$BASH_COMMAND" == _kc_precmd* || "$BASH_COMMAND" == _kc_request* ]] && return
  _kc_atprompt=
  local h cmd=$BASH_COMMAND
  h=$(HISTTIMEFORMAT= builtin history 1)
  if [[ $h =~ ^[[:space:]]*([0-9]+)[*]?[[:space:]]+(.*)$ ]]; then
    # A command that didn't go into history (HISTCONTROL=ignorespace,
    # ignoredups) leaves the previous one there: use what bash is running.
    if [[ "${BASH_REMATCH[1]}" != "$_kc_lasthist" ]]; then
      _kc_lasthist=${BASH_REMATCH[1]}
      cmd=${BASH_REMATCH[2]}
    fi
  fi
  _kc_osc "cmd;$(_kc_b64 "$cmd")"
  _kc_running=1
}

_kc_request() {
  local f="$KC_DIR/request"
  [[ -r "$f" ]] || return 0
  # No $(...) here: in a bind -x it spoils the line bash runs next.
  local req; IFS= read -r -d '' req <"$f"; command rm -f -- "$f"
  local action=${req%%$'\n'*} text=${req#*$'\n'}
  [[ $req == *$'\n'* ]] || text=
  case $action in
    insert)
      READLINE_LINE=$text; READLINE_POINT=${#text} ;;
    cut)
      local s=${text% *} e=${text#* }
      READLINE_LINE=${READLINE_LINE:0:s}${READLINE_LINE:e}; READLINE_POINT=$s ;;
    line)
      READLINE_LINE=$text; READLINE_POINT=${#text} ;;
  esac
}

if [[ -n "$bash_preexec_imported" ]]; then
  # bash-preexec owns the DEBUG trap and PROMPT_COMMAND: join in.
  _kc_bp_preexec() { _kc_osc "cmd;$(_kc_b64 "$1")"; _kc_running=1; }
  precmd_functions=(_kc_precmd "${precmd_functions[@]}" _kc_prompt_end)
  preexec_functions+=(_kc_bp_preexec)
else
  # A newline, not "; ", after the user's own, which may end with ";".
  PROMPT_COMMAND="_kc_precmd${PROMPT_COMMAND:+; $PROMPT_COMMAND}"
  # Before 5.1, bash runs only the first element of an array.
  if (( ${#PROMPT_COMMAND[@]} > 1 && BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] >= 501 )); then
    PROMPT_COMMAND+=(_kc_prompt_end)
  else
    PROMPT_COMMAND+=$'\n_kc_prompt_end'
  fi
  trap '_kc_preexec' DEBUG
fi

if (( BASH_VERSINFO[0] >= 4 )); then
  bind -x '"\e[9919~": _kc_request'
  _kc_osc "hello;bash;request,cut"
else
  _kc_osc "hello;bash;"
fi
