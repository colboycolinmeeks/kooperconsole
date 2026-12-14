# Kooper Console (kc): zsh loads this first because kc points ZDOTDIR here.
# It puts your ZDOTDIR back, runs your own .zshenv, and loads kc's shell
# integration. zsh then reads your .zprofile, .zshrc and .zlogin as usual.
if [[ -n "${KC_ZDOTDIR+X}" ]]; then
  if [[ -n "$KC_ZDOTDIR" ]]; then
    ZDOTDIR=$KC_ZDOTDIR
  else
    builtin unset ZDOTDIR
  fi
  builtin unset KC_ZDOTDIR
fi
{
  builtin typeset _kc_file=${ZDOTDIR-$HOME}/.zshenv
  [[ ! -r "$_kc_file" ]] || builtin source -- "$_kc_file"
} always {
  if [[ -o interactive && -n "$KC_INTEGRATION" && -r "$KC_INTEGRATION/kc.zsh" ]]; then
    builtin source -- "$KC_INTEGRATION/kc.zsh"
  fi
  builtin unset _kc_file
}
