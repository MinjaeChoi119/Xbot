# Xbot


A Python bot that tracks one song's ranking across five Korean music streaming charts and posts the movement to X (formerly Twitter).


Written on request for a family member, then deployed on AWS and kept running in production for several weeks.


## What it does


1. Collects the song's current rank from five services
   - **Melon** (`melon.com/chart`), **Genie** (`genie.co.kr/chart/top200`, paged 1–4), **Bugs** (`music.bugs.co.kr/chart`) — scraped with `requests` + `BeautifulSoup`
   - **Flo** and **Vibe** — read through the open-source [flo-chart.py](https://github.com/gold24park/flo-chart.py) and [vibe-chart.py](https://github.com/gold24park/vibe-chart.py) libraries
2. Pulls the music video's view count from the **YouTube Data API** (`get_youtube_view_count()`)
3. Diffs each run against the ranks stored in `PriorRank.txt` (`rank_change()`) and renders the movement as 🔺 / 🔽 / =
4. Posts the formatted summary through `tweepy.Client.create_tweet()`, then writes the new ranks back to `PriorRank.txt`


## Files


| File | Purpose |
| --- | --- |
| `Xbot.py` | Scrapers, API calls, rank diffing, message formatting, posting |
| `PriorRank.txt` | Ranks from the previous run, one chart per line |
| `requirements.txt` | Dependencies |


## Running it


```bash
pip install -r requirements.txt
python Xbot.py
```


Credentials are read from constants at the top of `Xbot.py` — `YOUTUBE_API_KEY`, and the X keys `key`, `keySecret`, `accessToken`, `accessTokenSecret`, `bearer_token`. They ship empty; fill in your own before running.


The script runs once per invocation and has no scheduler of its own. In production it was driven on a schedule from an AWS instance.


## Notes


The three HTML scrapers were the fragile part — chart pages change their markup without warning, and each break meant re-reading the page structure and fixing selectors. Flo and Vibe were the opposite: the chart libraries wrap their JSON endpoints and stayed stable the whole time the bot ran.


Only the tracked song's position is read from each chart; nothing else is stored.

