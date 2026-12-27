# Xbot

Posts one song's rank on Korean music charts to X (formerly Twitter), with the change since the last post.

There are two versions in this repo.

| | What it is | Where |
| --- | --- | --- |
| Chartbong (차트응원봉), 2026 | Windows app that installs the bot in your own AWS account and turns it on and off | [`chartbong/`](chartbong) |
| Original script | Python script, run on AWS twice on paid commission for a fan account | [`Xbot.py`](Xbot.py) |

Both read Melon TOP100 and HOT100, Genie, Bugs, FLO, and VIBE, plus the YouTube view count of the music video.

## Chartbong

The original script had to be edited by hand for every song. Chartbong does the same job from a window, so the person running it does not need to code. The app is in Korean.

[Download Chartbong V4 (zip, 14 MB)](https://github.com/MinjaeChoi119/Xbot/raw/main/download/Chartbong-V4.zip). It has the EXE and a user guide in Korean. Windows shows a warning on first run because the EXE is not signed.

![Home screen with sample groups](docs/home.png)

The group names in the screenshots are made up.

### What changed from the script

- Log in to AWS in the browser. The login is kept in memory only and is gone when the app closes.
- Run several groups at once. Each group gets its own Lambda function and hourly schedule.
- See the post before it goes out, load the real ranks, and post right away if you want.
- Edit the song, video link, and hashtags in the app. The next post uses the new values.
- Delete a group and its function, schedule, roles, logs, settings, and keys are removed from AWS.
- The bot needs no outside Python packages. FLO and VIBE are now read directly.

### How it works

1. The app creates one CloudFormation stack per group, in the Seoul region.
2. EventBridge Scheduler starts the Lambda function once an hour.
3. The function reads the charts, compares the ranks with the last post, and posts to X.
4. Settings and the last ranks are kept in Parameter Store. X and YouTube keys are stored there as SecureString.

If browser login does not work, you can connect with an AWS access key. That key is encrypted with Windows DPAPI on your PC.

### Cost

- X charges about $0.015 per post (December 2026).
- The app sets an AWS budget that counts only its own bots and stops them when they cost more than $0.01. AWS bills late, so the stop can be late too. It can take up to 2 days before AWS starts counting.
- Loading ranks and posting from the app are limited to 1,000 times a day.

Deleting the EXE does not stop the bots, because they run on AWS. Delete the groups in the app first.

### Not checked yet

The budget stop has not been seen working on a real AWS account. The same goes for the cost tag that lets the budget count only these bots.

### Build

Needs Go and the [Wails v2](https://wails.io) CLI.

```bash
cd chartbong
go test ./core
wails build
```

| Path | Contents |
| --- | --- |
| `core/` | AWS login, groups, budget stop |
| `core/bot/index.py` | The bot that runs on Lambda |
| `core/template.yaml`, `core/guard.yaml` | CloudFormation templates |
| `frontend/dist/` | The app's screens |
| `cmd/dev/` | Opens the same screens in a browser for testing |
| `사용설명.txt` | User guide in Korean |

I designed and wrote the original bot, `Xbot.py`, myself. Building on that bot, I designed a Windows app so that non-experts can use it easily: bots run in the user's own AWS account, one bot per group, keys stored apart from the settings, a preview before posting, and a budget stop. I used AI (Claude) to write the code for this extension. That is the code in `chartbong/`, including the new version of the bot in `core/bot/index.py`.

Fonts are Bagel Fat One and Pretendard, under the SIL Open Font License 1.1. The license texts are in [`chartbong/licenses/`](chartbong/licenses).

## Original script

```bash
pip install -r requirements.txt
python Xbot.py
```

Fill in the empty key constants at the top of `Xbot.py` first. The script posts once each time it runs and has no scheduler of its own. On AWS it was started on a schedule. `PriorRank.txt` keeps the ranks from the last run.
