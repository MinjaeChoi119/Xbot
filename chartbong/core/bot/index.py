"""차트응원봉 봇: 음원 순위와 유튜브 조회수를 한 시간에 한 번 X에 올린다.

외부 라이브러리 없이 람다 기본 환경(boto3 포함)만으로 돈다.
"""
import base64
import concurrent.futures as cf
import hashlib
import hmac
import json
import os
import re
import secrets
import time
import urllib.error
import urllib.request
from datetime import datetime, timedelta, timezone
from html.parser import HTMLParser
from urllib.parse import parse_qs, quote, urlencode, urlparse

import boto3
from botocore.config import Config

BASE = os.environ["PARAM_BASE"]
KST = timezone(timedelta(hours=9))
FETCH_DEADLINE = 25
UA = ("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
UA_MOBILE = ("Mozilla/5.0 (Linux; Android 6.0; Nexus 5 Build/MRA58N) AppleWebKit/537.36 "
             "(KHTML, like Gecko) Chrome/112.0.0.0 Mobile Safari/537.36")
HEARTS = {"#ff4f7b": "🩷", "#e5303f": "❤️", "#ff8a3c": "🧡", "#ffd63d": "💛", "#8edb4b": "💚",
          "#17b890": "💚", "#35c3f0": "🩵", "#3d6bff": "💙", "#8b6cf0": "💜", "#c9b8ff": "💜"}
VOID = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link",
        "meta", "source", "track", "wbr"}

ssm = boto3.client("ssm")


class BotError(Exception):
    def __init__(self, code, detail="", retry=False):
        super().__init__(f"{code}: {detail}")
        self.code, self.detail, self.retry = code, detail, retry


# ---------- 저장소 ----------

def load(name, secret=False, default=None):
    try:
        r = ssm.get_parameter(Name=f"{BASE}/{name}", WithDecryption=secret)
        return json.loads(r["Parameter"]["Value"])
    except ssm.exceptions.ParameterNotFound:
        return default


def save_state(state):
    ssm.put_parameter(Name=f"{BASE}/state", Type="String", Overwrite=True,
                      Value=json.dumps(state, ensure_ascii=False))


# ---------- 웹 ----------

def fetch(url, headers=None, tries=2):
    for left in range(tries - 1, -1, -1):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": UA, **(headers or {})})
            with urllib.request.urlopen(req, timeout=8) as r:
                return r.read().decode("utf-8", "replace")
        except urllib.error.HTTPError as e:
            if not left or e.code < 500:
                raise
        except OSError:
            if not left:
                raise
        time.sleep(0.5)


class Picker(HTMLParser):
    """(태그, 클래스들, 부모 조건들)에 맞는 요소의 글자를 순서대로 모은다."""

    def __init__(self, rules):
        super().__init__(convert_charrefs=True)
        self.rules, self.found = rules, {k: [] for k in rules}
        self.stack, self.open = [], []

    def handle_starttag(self, tag, attrs):
        if tag in VOID:
            return
        self.stack.append((tag, set((dict(attrs).get("class") or "").split())))
        for name, path in self.rules.items():
            if len(self.stack) >= len(path) and all(
                    t == st and c <= sc for (t, c), (st, sc) in zip(path, self.stack[-len(path):])):
                self.found[name].append("")
                self.open.append((len(self.stack), name, len(self.found[name]) - 1))

    def handle_endtag(self, tag):
        for i in range(len(self.stack) - 1, -1, -1):
            if self.stack[i][0] == tag:
                del self.stack[i:]
                self.open = [o for o in self.open if o[0] <= i]
                return

    def handle_data(self, data):
        for _, name, i in self.open:
            self.found[name][i] += data


def pick(html, title, artist):
    p = Picker({"t": title, "a": artist})
    p.feed(html)
    titles, artists = ([" ".join(x.split()) for x in p.found[k]] for k in "ta")
    if len(artists) != len(titles):
        artists = [""] * len(titles)
    return list(zip(titles, artists))


# ---------- 차트: 모두 [(제목, 가수), ...]를 순위 순서로 돌려준다 ----------

def melon(url):
    return pick(fetch(url),
                [("div", {"ellipsis", "rank01"}), ("span", set()), ("a", set())],
                [("div", {"ellipsis", "rank02"})])


def melon_top(now):
    return melon("https://www.melon.com/chart/index.htm")


def melon_hot(now):
    return melon("https://www.melon.com/chart/hot100/index.htm")


def genie(now):
    def page(t, n):
        return pick(fetch(f"https://www.genie.co.kr/chart/top200?ditc=D&ymd={t:%Y%m%d}&hh={t:%H}&rtm=Y&pg={n}"),
                    [("a", {"title", "ellipsis"})], [("a", {"artist", "ellipsis"})])
    first = page(now, 1)
    if not first:  # 정각 직후라 새 순위가 아직 없으면 한 시간 전 것
        now -= timedelta(hours=1)
        first = page(now, 1)
    if not first:
        return []
    with cf.ThreadPoolExecutor(3) as ex:
        for part in ex.map(lambda n: page(now, n), (2, 3, 4)):
            if not part:
                break
            first += part
    return first


def bugs(now):
    return pick(fetch("https://music.bugs.co.kr/chart"), [("p", {"title"})], [("p", {"artist"})])


def flo(now):
    d = json.loads(fetch("https://api.music-flo.com/display/v1/browser/chart/1/list?mixYn=N",
                         {"User-Agent": "okhttp/4.9.2", "x-gm-app-name": "FLO", "x-gm-app-version": ""}))
    return [(t["name"], t["representationArtist"]["name"]) for t in d["data"]["trackList"]]


def vibe(now):
    d = json.loads(fetch("https://apis.naver.com/vibeWeb/musicapiweb/vibe/v1/chart/track/total?start=1&display=100",
                         {"User-Agent": UA_MOBILE, "Accept": "application/json"}))
    tracks = sorted(d["response"]["result"]["chart"]["items"]["tracks"],
                    key=lambda t: int(t["rank"]["currentRank"]))
    return [(t["trackTitle"], ", ".join(a["artistName"] for a in t["artists"])) for t in tracks]


CHARTS = {
    "melon_top": ("멜론TOP100", melon_top),
    "melon_hot": ("멜론HOT100", melon_hot),
    "genie": ("지니", genie),
    "bugs": ("벅스", bugs),
    "flo": ("플로", flo),
    "vibe": ("바이브", vibe),
}


def norm(s):
    return " ".join(s.split()).casefold()


def find_rank(songs, title, artist):
    """(순위 또는 '-', 안내). 제목이 똑같은 곡을 먼저, 없으면 제목이 들어간 곡을 고른다."""
    want = norm(title)
    names = [norm(a) for a in artist.split(",") if a.strip()]
    hits = [(i + 1, norm(t), a) for i, (t, a) in enumerate(songs) if want in norm(t)]
    ok = [h for h in hits if not names or not h[2] or any(n in norm(h[2]) for n in names)]
    if ok:
        return next((h for h in ok if h[1] == want), ok[0])[0], ""
    if hits:
        return "-", f"제목은 같지만 가수가 '{hits[0][2]}'인 곡이 {hits[0][0]}위에 있어요"
    return "-", ""


# ---------- 유튜브 ----------

def video_id(url):
    p = urlparse(url if "//" in url else "https://" + url)
    host = (p.hostname or "").removeprefix("www.").removeprefix("m.")
    if host == "youtu.be":
        return p.path.strip("/").split("/")[0]
    if host in ("youtube.com", "music.youtube.com"):
        parts = p.path.strip("/").split("/")
        if len(parts) > 1 and parts[0] in ("shorts", "live", "embed"):
            return parts[1]
        return parse_qs(p.query).get("v", [""])[0]
    return ""


def views(url, key):
    q = urlencode({"part": "statistics", "id": video_id(url), "key": key})
    items = json.loads(fetch("https://www.googleapis.com/youtube/v3/videos?" + q))["items"]
    return int(items[0]["statistics"]["viewCount"])


# ---------- X ----------

def oauth_header(method, url, keys):
    enc = lambda s: quote(str(s), safe="-._~")
    o = {
        "oauth_consumer_key": keys["x_api_key"],
        "oauth_nonce": secrets.token_hex(16),
        "oauth_signature_method": "HMAC-SHA1",
        "oauth_timestamp": str(int(time.time())),
        "oauth_token": keys["x_access_token"],
        "oauth_version": "1.0",
    }
    base = "&".join(enc(x) for x in (method, url, "&".join(f"{enc(k)}={enc(o[k])}" for k in sorted(o))))
    sign_key = f"{enc(keys['x_api_secret'])}&{enc(keys['x_access_secret'])}"
    o["oauth_signature"] = base64.b64encode(
        hmac.new(sign_key.encode(), base.encode(), hashlib.sha1).digest()).decode()
    return "OAuth " + ", ".join(f'{k}="{enc(v)}"' for k, v in sorted(o.items()))


def post_to_x(text, keys):
    url = "https://api.x.com/2/tweets"
    for left in (1, 0):
        req = urllib.request.Request(url, data=json.dumps({"text": text}).encode(), method="POST", headers={
            "Authorization": oauth_header("POST", url, keys),
            "Content-Type": "application/json", "User-Agent": "chartbong"})
        try:
            with urllib.request.urlopen(req, timeout=10) as r:
                return json.loads(r.read())["data"]["id"]
        except urllib.error.HTTPError as e:
            body = e.read().decode("utf-8", "replace")[:300]
            if e.code in (429, 503) and left:
                time.sleep(3)
                continue
            if e.code == 403 and "duplicate" in body.lower():
                raise BotError("x_duplicate", body)
            raise BotError(f"x_{e.code}", body, retry=e.code in (429, 503))
        except (OSError, ValueError, KeyError) as e:
            # 올라갔는지 알 수 없다. 두 번 올리지 않도록 다시 시도하지 않는다.
            raise BotError("x_unknown", repr(e))


# ---------- 글 만들기 ----------

def change(prev, cur):
    if not isinstance(prev, int) or not isinstance(cur, int):
        return ""
    if prev == cur:
        return "(=)"
    return f"(🔺{prev - cur})" if prev > cur else f"(🔽{cur - prev})"


def collect(cfg, keys, now):
    jobs = {k: (lambda f=CHARTS[k][1]: f(now)) for k in CHARTS}
    if cfg.get("video_url") and keys.get("youtube_key"):
        jobs["youtube"] = lambda: views(cfg["video_url"], keys["youtube_key"])
    ranks, notes, count = {}, {}, None
    ex = cf.ThreadPoolExecutor(len(jobs) or 1)
    futures = {k: ex.submit(f) for k, f in jobs.items()}
    cf.wait(futures.values(), timeout=FETCH_DEADLINE)
    for k, f in futures.items():
        try:
            if not f.done():
                raise TimeoutError("너무 오래 걸림")
            got = f.result()
            if k == "youtube":
                count = got
                continue
            if not got:
                raise ValueError("순위표가 비어 있음")
            ranks[k], note = find_rank(got, cfg["title"], cfg.get("artist", ""))
            if note:
                notes[k] = note
        except Exception as e:
            print("fetch failed:", k, type(e).__name__, getattr(e, "code", ""))
            notes[k] = "지금 확인하지 못했어요"
    ex.shutdown(wait=False, cancel_futures=True)
    return ranks, notes, count


def build_text(cfg, now, ranks, prev, count):
    lines = [f"{HEARTS.get(cfg.get('color'), '❤️')} {cfg['title']} {now:%Y-%m-%d %H}:00", ""]
    for k, (label, _) in CHARTS.items():
        lines.append(f"{label} {ranks.get(k, '확인 안 됨')} {change(prev.get(k), ranks.get(k))}".rstrip())
    if count is not None:
        lines.append(f"🎞️ {count}회")
    if cfg.get("hashtag", "").strip():
        lines += ["", cfg["hashtag"].strip()]
    return "\n".join(lines)


# ---------- 요금 제한 ----------

def turn_on_tag(state, now):
    """예산이 이 봇의 요금만 셀 수 있게 태그를 켠다. 켜졌으면 다시 하지 않는다.

    새 태그는 만든 지 하루쯤 뒤부터 켤 수 있어서, 하루 뒤에 시작해 하루 한 번, 14번까지만 한다.
    """
    t = state.setdefault("tag", {"tries": 0, "next": (now + timedelta(days=1)).isoformat(timespec="seconds")})
    if t.get("done") or t["tries"] >= 14 or now < datetime.fromisoformat(t["next"]):
        return
    t.update(tries=t["tries"] + 1, next=(now + timedelta(days=1)).isoformat(timespec="seconds"))
    try:
        ce = boto3.client("ce", region_name="us-east-1", config=Config(
            connect_timeout=3, read_timeout=6, retries={"total_max_attempts": 1}))
        r = ce.update_cost_allocation_tags_status(
            CostAllocationTagsStatus=[{"TagKey": "chartbong", "Status": "Active"}])
        t["done"] = not r.get("Errors")
        t["why"] = r["Errors"][0].get("Code", "") if r.get("Errors") else ""
    except Exception as e:
        t["why"] = getattr(e, "response", {}).get("Error", {}).get("Code", type(e).__name__)
    print("tag:", t)


def handler(event, context):
    event = event or {}
    now = datetime.now(KST)
    hour = f"{now:%Y-%m-%d %H}"
    cfg = load("config")
    keys = load("secrets", secret=True, default={})
    state = load("state", default={})
    # show는 창에 보이던 글이다. 순위를 다시 읽지 않고 그대로 올린다.
    preview, show = event.get("preview"), event.get("show")
    force = event.get("force") or show
    if not (preview or force) and hour in (state.get("posted"), state.get("pending")):
        return {"ok": True, "skipped": True}

    prev = state.get("ranks", {})
    if show:
        if datetime.fromisoformat(show["time"]).strftime("%Y-%m-%d %H") != hour:
            return {"ok": False, "error": "old"}
        ranks, text = show["ranks"], show["text"]
        result = {**show, "ok": True}
    else:
        ranks, notes, count = collect(cfg, keys, now)
        text = build_text(cfg, now, ranks, prev, count)
        result = {"ok": True, "time": now.isoformat(timespec="seconds"), "text": text, "notes": notes,
                  "ranks": ranks, "changes": {k: change(prev.get(k), v) for k, v in ranks.items()},
                  "count": count, "song": [cfg["title"], cfg.get("artist", ""), cfg.get("video_url", "")]}
    if preview:
        return result

    try:
        if not ranks:
            raise BotError("charts_down", retry=True)
        state["pending"] = hour
        save_state(state)
        result["id"] = post_to_x(text, keys)
    except BotError as e:
        print("post failed:", e)
        if e.code != "x_unknown":
            state.pop("pending", None)
        state["last"] = {**result, "ok": False, "error": e.code}
        save_state(state)
        if e.retry and not force:
            raise  # 람다가 조금 뒤 다시 실행한다
        return state["last"]

    state.pop("pending", None)
    state.update(posted=hour, ranks={**prev, **ranks}, last=result)
    if not force and context and context.get_remaining_time_in_millis() > 15000:
        turn_on_tag(state, now)
    try:
        save_state(state)
    except Exception as e:  # 이미 올라간 글이니 실패로 만들어 다시 올리게 하지 않는다
        print("save failed:", repr(e))
    return result
