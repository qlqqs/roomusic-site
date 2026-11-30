#!/usr/bin/env bash
# 重新生成首页的展示字体子集：改了标题文字后运行一次。
# 中文标题用思源宋体：h1 用 Heavy，其余标题用 Light，只取 index.html 里用到的汉字；拉丁字母与数字用 Cormorant Garamond，h1 里的拉丁字母用 Bold。
# 字体以 SIL OFL 1.1 授权，见 OFL.txt。
set -euo pipefail
cd "$(dirname "$0")"
ua='Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36'
chars() {
  python3 - "$1" <<'PY'
import re, sys
html = open("../index.html", encoding="utf-8").read()
text = "".join(re.findall(sys.argv[1], html, re.S))
print("".join(sorted({c for c in re.sub(r"<[^>]+>", "", text) if ord(c) > 0x2e80})))
PY
}
zh=$(chars '<h[23][^>]*>(.*?)</h[23]>')
zh_h1=$(chars '<h1[^>]*>(.*?)</h1>')
latin=$(python3 -c 'print("".join(chr(c) for c in range(32, 127)))')
fetch() {
  local q css url
  q=$(python3 -c 'import sys, urllib.parse; print(urllib.parse.quote(sys.argv[1]))' "$2")
  css=$(curl -fsS -A "$ua" "https://fonts.googleapis.com/css2?family=$1&text=$q")
  url=$(grep -o 'https://[^)]*' <<<"$css" | head -1)
  curl -fsS -A "$ua" -o "$3" "$url"
  echo "$3 $(stat -c %s "$3") bytes"
}
fetch 'Noto+Serif+SC:wght@300' "$zh" noto-serif-sc-300.woff2
fetch 'Noto+Serif+SC:wght@900' "$zh_h1" noto-serif-sc-900.woff2
fetch 'Cormorant+Garamond:wght@300' "$latin" cormorant-300.woff2
fetch 'Cormorant+Garamond:wght@500' "$latin" cormorant-500.woff2
fetch 'Cormorant+Garamond:wght@700' "$latin" cormorant-700.woff2
