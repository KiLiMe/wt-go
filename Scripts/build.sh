#!/usr/bin/env bash
# Viva builds and the portable distribution use the same resource staging.
set -euo pipefail

usage() {
    cat <<'EOF'
用法：
  ./Scripts/build.sh            构建到 build/<os>-<arch>/vivaterm（macOS 为 vivaterm.app；真机测试就用它），
  ./Scripts/build.sh --test     编译前先跑 gofmt -l、go vet 与 go test
  ./Scripts/build.sh --clean    先清理 build 里的产物再编译，保留便携模式的 data/
  ./Scripts/build.sh --package  只出分发包：go run ./tools/vivabuild -out dist（macOS 为未签名 .app；不造安装器）
  ./Scripts/build.sh --install  再装到本机（Linux 桌面）：~/.local/opt/vivaterm 与菜单项，
                                升级不碰 data/（设置就存在里面）
  ./Scripts/build.sh --expect 0.3.0
                                断言 viva.toml 里的版本就是这一串（发版时对 tag 用）

平台取自 go env GOOS / GOARCH。
EOF
}

clean=0
test=0
package=0
install=0
expect=''
while [ "$#" -gt 0 ]; do
    case "$1" in
        --clean) clean=1 ;;
        --test) test=1 ;;
        --package) package=1 ;;
        --install) install=1 ;;
        --expect)
            if [ "$#" -lt 2 ]; then
                printf '  [ERR] --expect 后面要跟版本号（不带 v）。\n' >&2
                exit 2
            fi
            expect=$2
            shift
            ;;
        -h | --help)
            usage
            exit 0
            ;;
        *)
            printf '  [ERR] 不认识的参数：%s（用 --help 看用法）\n' "$1" >&2
            exit 2
            ;;
    esac
    shift
done

# The script sits in Scripts/; the repository is the directory above it, which
# go and Viva both run from.
script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
root=$(dirname -- "$script_dir")
build_dir="$root/build"

if ! command -v go >/dev/null 2>&1; then
    printf '  [ERR] 找不到 go，请先安装 Go 1.27+。\n' >&2
    exit 1
fi

if [ ! -f "$root/viva.toml" ]; then
    printf '  [ERR] 找不到 %s：版本、图标与产物名都在它里面。\n' "$root/viva.toml" >&2
    exit 1
fi
# The version comes from viva.toml alone; --expect is only an assertion.
# awk, not sed | head: under pipefail a writer killed by SIGPIPE would take the
# script down with it.
target=$(awk -F'"' '/^version[[:space:]]*=/ { print $2; exit }' "$root/viva.toml")
if ! printf '%s' "$target" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
    printf '  [ERR] viva.toml 的 version 要是不带 v 的三段数字（tag 去掉 v）：%s\n' "$target" >&2
    exit 1
fi
if [ -n "$expect" ] && [ "$expect" != "$target" ]; then
    printf '  [ERR] 版本对不上：--expect 是 %s，viva.toml 里是 %s。\n' "$expect" "$target" >&2
    exit 1
fi
# --package stops at dist/, so a box that asked for both would silently not
# install: say which flag it is answering.
if [ "$package" -eq 1 ] && [ "$install" -eq 1 ]; then
    printf '  [ERR] --package 只出分发包，--install 装到本机：只能挑一个。\n' >&2
    exit 2
fi

goos=$(go env GOOS)
goarch=$(go env GOARCH)
exe="$build_dir/$goos-$goarch/vivaterm"
if [ "$goos" = darwin ]; then
    exe="$build_dir/$goos-$goarch/vivaterm.app/Contents/MacOS/vivaterm"
fi

if [ "$clean" -eq 1 ]; then
    if [ -L "$build_dir" ]; then
        rm -f -- "$build_dir"
    elif [ -d "$build_dir" ]; then
        (
            # A local build can run in portable mode; its data holds settings
            # and logs, not build artifacts. Never follow a platform symlink.
            shopt -s dotglob nullglob
            for entry in "$build_dir/$goos-$goarch"; do
                if [ -d "$entry" ] && [ ! -L "$entry" ]; then
                    for artifact in "$entry"/*; do
                        if [ "${artifact##*/}" != data ] || [ ! -d "$artifact" ]; then
                            rm -rf -- "$artifact"
                        fi
                    done
                else
                    rm -rf -- "$entry"
                fi
            done
        )
    fi
fi

cd -- "$root"

if [ "$test" -eq 1 ]; then
    # Include new and moved sources without traversing local reference projects.
    unformatted=$(gofmt -l ./*.go internal locales tools legacy)
    if [ -n "$unformatted" ]; then
        printf '  [ERR] 需要 gofmt：\n%s\n' "$unformatted" >&2
        exit 1
    fi
    go vet ./... || {
        printf '  [ERR] go vet 失败。\n' >&2
        exit 1
    }
    # ./... rather than ./internal/...: the locales coverage tests run in CI too,
    # and a local build should not check less than a release does.
    go run ./tools/ghostty
    go test ./... || {
        printf '  [ERR] 测试失败。\n' >&2
        exit 1
    }
fi

if [ "$package" -eq 1 ]; then
    go run ./tools/vivabuild -out dist || {
        printf '  [ERR] 打包失败。\n' >&2
        exit 1
    }
    printf '  [OK] %s v%s\n' "$root/dist" "$target"
    exit 0
fi

# viva package refuses an existing directory that is not a bundle, so let
# it create the .app itself on macOS.
if [ "$goos" != darwin ]; then
    mkdir -p -- "$(dirname -- "$exe")"
fi

# A running test instance holds the output file open, and Linux then refuses
# to write it (ETXTBSY, an exec of the truncated binary otherwise): find who
# holds it and say so. macOS has no /proc and allows replacing a running
# binary, so the check only applies where it can.
if [ -d /proc ]; then
    exe_real=$(cd -- "$(dirname -- "$exe")" && pwd)/$(basename -- "$exe")
    pids=''
    for link in /proc/[0-9]*/exe; do
        [ -L "$link" ] || continue
        # target_link, not target: target is the version, and readlink would
        # overwrite it with a path before the build reports it.
        target_link=$(readlink -- "$link" 2>/dev/null) || continue
        if [ "$target_link" = "$exe_real" ]; then
            pid=${link#/proc/}
            pid=${pid%/exe}
            pids="${pids:+$pids, }$pid"
        fi
    done
    if [ -n "$pids" ]; then
        printf '  [ERR] 正在运行的 vivaterm（PID %s）占着输出文件：先关掉它的窗口再编译。\n' "$pids" >&2
        exit 1
    fi
fi

go run ./tools/vivabuild -out build

bytes=$(wc -c <"$exe" | tr -d ' ')
printf '  [OK] %s v%s (%d MB)\n' "$exe" "$target" "$((bytes / 1048576))"

# --install puts this build where a Linux desktop already keeps an app: one
# directory of files under ~/.local/opt, plus its menu entry.
if [ "$install" -eq 1 ]; then
    # --install lays out a directory of files beside the binary for a Linux
    # desktop menu entry; Windows and macOS ship portable zip packages, so this
    # layout is Linux-only.
    if [ "$goos" != linux ]; then
        printf '  [ERR] --install 只装 Linux 桌面（Windows/macOS 便携包直接解压使用）。\n' >&2
        exit 1
    fi
    src=$(dirname -- "$exe")
    app_dir="$HOME/.local/opt/vivaterm"
    menu_dir="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
    manifest="$src/.vivaterm-files"
    if [ ! -f "$manifest" ]; then
        printf '  [ERR] 找不到 %s：安装清单由 vivabuild 写在产物旁边。\n' "$manifest" >&2
        exit 1
    fi
    mkdir -p -- "$app_dir" "$menu_dir"
    while IFS= read -r entry; do
        case "$entry" in
            # data/ is the settings directory, handled below; the menu entry is
            # rewritten with absolute paths, also below.
            '' | data | vivaterm.desktop) continue ;;
        esac
        [ -e "$src/$entry" ] || continue
        # Rename over the old file instead of writing it: a running vivaterm holds
        # the binary open and Linux refuses in-place writes (ETXTBSY), while
        # replacing the name is always allowed.
        cp -f -- "$src/$entry" "$app_dir/$entry.new"
        mv -f -- "$app_dir/$entry.new" "$app_dir/$entry"
    done <"$manifest"
    # data/ is what makes the copy portable, and settings.json lives in it:
    # create it when missing, never replace it, so an upgrade keeps settings.
    if [ ! -d "$app_dir/data" ]; then
        mkdir -p -- "$app_dir/data"
        if [ -f "$src/data/README.txt" ]; then
            cp -f -- "$src/data/README.txt" "$app_dir/data/README.txt"
        fi
    fi
    # The desktop entry names the binary by name, which only resolves from
    # inside its directory; the installed copy names the paths it installed.
    sed -e "s|^Exec=.*|Exec=\"$app_dir/vivaterm\"|" \
        -e "s|^Icon=.*|Icon=$app_dir/icon.png|" \
        -- "$src/vivaterm.desktop" >"$app_dir/vivaterm.desktop"
    cp -f -- "$app_dir/vivaterm.desktop" "$menu_dir/vivaterm.desktop"
    # Menus cache their entries; without this the new one can wait for a login.
    if command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database "$menu_dir" >/dev/null 2>&1 || true
    fi
    printf '  [OK] 已装 v%s 到 %s（菜单项 %s）\n' "$target" "$app_dir" "$menu_dir/vivaterm.desktop"
fi