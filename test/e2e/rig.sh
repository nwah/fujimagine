#!/bin/sh
# A private Atari, FujiNet-PC and Fujimagine server for end-to-end tests.
#   rig.sh start DIR | stop DIR | alt DIR CMD...
#   rig.sh screen DIR      replaces the server by one with its screen, here
#   rig.sh emulator DIR    opens the emulator again after it was closed
# Needs ALTIRRA (the AltirraSDL binary), ALTPY (alt.py) and FUJINET_PC (a built
# FujiNet-PC folder). macOS only, because of tnfsport.c. By default the emulator
# has no window and a fake agent answers. To try it by hand, set WINDOW=1,
# AGENT=claude or codex, PROJECTS to a folder to keep the apps in, and SETUP_ARGS
# to more setup options.
set -e
here=$(cd "$(dirname "$0")" && pwd); root=$(cd "$here/../.." && pwd)
dir=$2
export TMPDIR="$dir/tmp" FUJIMAGINE_CONFIG="$dir/config" XDG_CONFIG_HOME="$dir/alt"
alt() { python3 "$ALTPY" "$@"; }
emulator() {
    rm -f "$dir"/tmp/altirra-bridge-*.token
    if [ -n "$WINDOW" ]; then
        set --
    else
        export SDL_VIDEODRIVER=dummy SDL_RENDER_DRIVER=software
        set -- --headless --renderer sdlrenderer
    fi
    "$ALTIRRA" --bridge=tcp:127.0.0.1:0 --pacing=realtime "$@" > "$dir/alt.log" 2>&1 & echo $! > "$dir/alt.pid"
    until ls "$dir"/tmp/altirra-bridge-*.token >/dev/null 2>&1; do sleep 0.2; done
    python3 - "$ALTPY" "$(cat "$dir/sio")" <<'P'
import runpy, sys
sys.argv = [sys.argv[1], "devs", sys.argv[2]]
g = runpy.run_path(sys.argv[0])
with g["AltirraBridge"].from_token_file(g["tok"]) as a:
    a.config_many(machine="800XL", memory="64K", basic="false", siopatch="off", fastboot="off")
    a.device_add("netsio", port=int(sys.argv[2]), bind_address="127.0.0.1")
    a.resume()
P
}
case $1 in
start)
    mkdir -p "$dir/tmp" "$dir/config" "$dir/alt" "$dir/fn/SD" "$dir/bin"
    # A new web port each time: FujiNet-PC cannot reuse one that is closing.
    WEB=$((20000 + $$ % 10000)) SIO=${SIO:-9877}; echo $$ > "$dir/start.pid"; echo "$SIO" > "$dir/sio"
    cc -dynamiclib -o "$dir/tnfsport.dylib" "$here/tnfsport.c"
    cp -R "$FUJINET_PC/data" "$FUJINET_PC/fujinet" "$dir/fn/"
    awk -v p=$SIO '{sub(/\r$/,"")} /^\[/{s=$0} s=="[BOIP]"&&/^port=/{$0="port=" p} s=="[Host2]"&&/^name=/{$0="name="}1' \
        "$FUJINET_PC/fnconfig.ini" > "$dir/fn/fnconfig.ini"
    PROJECTS=${PROJECTS:-$dir/projects}
    if [ -z "$AGENT" ]; then
        cp "$here/fake-agent" "$dir/bin/codex"
        cl65 -t atari -o "$dir/bin/sample.xex" "$here/sample.c" "$root/template/dev/help_key.s"
        AGENT=codex PATH="$dir/bin:$PATH"
    fi
    emulator
    # FujiNet-PC exits with 75 to be restarted. macOS drops DYLD_* when it starts
    # /bin/sh, so run-fujinet cannot be used to pass it on.
    cat > "$dir/fn/loop.sh" <<L
cd "$dir/fn"; rc=75
while [ \$rc -eq 75 ]; do
    DYLD_INSERT_LIBRARIES="$dir/tnfsport.dylib" ./fujinet -c fnconfig.ini -s SD -u http://127.0.0.1:$WEB; rc=\$?
done
L
    sh "$dir/fn/loop.sh" > "$dir/fn.log" 2>&1 & echo $! > "$dir/fn.pid"
    until curl -sf http://127.0.0.1:$WEB/api/v1/status >/dev/null; do sleep 0.3; done
    "$root/bin/fujimagine" setup $SETUP_ARGS --fujinet 127.0.0.1:$WEB --agent $AGENT --projects "$PROJECTS" --emulator "$ALTIRRA"
    "$root/bin/fujimagine" serve --tnfs-port 26384 > "$dir/serve.log" 2>&1 & echo $! > "$dir/serve.pid"
    sleep 1; alt cold; alt resume; rm "$dir/start.pid" ;;
emulator)
    emulator; sleep 2; alt cold; alt resume ;;
screen)
    kill "$(cat "$dir/serve.pid")" 2>/dev/null || :
    sleep 1; exec "$root/bin/fujimagine" --tnfs-port 26384 ;;
stop)
    kill "$(cat "$dir/start.pid" 2>/dev/null)" "$(cat "$dir/serve.pid")" 2>/dev/null || :
    fn=$(cat "$dir/fn.pid"); kids=$(pgrep -P "$fn" || :)
    kill "$fn" $kids 2>/dev/null || :
    kill -9 "$(cat "$dir/alt.pid")" 2>/dev/null || : ;; # it ignores SIGTERM
alt) shift 2; alt "$@" ;;
esac
