from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.chrome.service import Service as ChromeService
import requests
from bs4 import BeautifulSoup
from vibe import ChartData as VibeChartData
from flo import ChartData as FloChartData
from pathlib import Path
from datetime import datetime
from urllib.parse import urlparse, parse_qs
import time 

h = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"}

#Youtube API
YOUTUBE_API_KEY = ""

key = ""
keySecret = ""
accessToken = ""
accessTokenSecret = ""
bearer_token=""

#Song information
target_title = 'BANG BANG'
video_url = 'https://www.youtube.com/watch?v=9qkpcLK422o'

#Hashtag
hashtag = '#Test #test'

#Prior information
rankfile_path = Path(__file__).parent / "PriorRank.txt"
f = open(rankfile_path,'r', encoding='utf-8')
rank = f.read()
rank=rank.split('\n')
f.close()

class Scrape:
    def __init__(self, URL, header):
        self.chart_url = URL
        self.titles = []
        self.header = header

    def fetch_data(self, page=None):
        page_url = f"{self.chart_url}&pg={page}" if page is not None else self.chart_url
        request = requests.get(page_url, headers=self.header)
        html = request.text
        soup = BeautifulSoup(html, 'html.parser')
        return soup

    def get_titles(self, selector):
        soup = self.fetch_data()
        self.titles = soup.select(selector)

    def Bugs_data(self):
        self.get_titles('p.title')  # Bugs 차트에서 타이틀을 가져오는 함수

    def Melon_data(self):
        self.get_titles('div.ellipsis.rank01 > span > a')  # Melon 차트에서 타이틀을 가져오는 함수

    def Genie_data(self):
        self.titles = []
        for page in range(1, 5):  # Assuming 50 songs per page and you want top 200
            selector = 'a.title.ellipsis'
            soup = self.fetch_data(page)
            titles = soup.select(selector)
            if not titles:
                break
            self.titles.extend(titles)  # Genie 차트에서 타이틀을 가져오는 함수

    def find_rank(self):
        for i, title in enumerate(self.titles):
            if target_title in title.text.strip().split('\n')[0]:  # 부분 일치로 찾기
                return i + 1
        return '-'
    
    def rank_change(self,prev_rank):
        if prev_rank == '-' or self.find_rank() == '-': return ''
        elif int(prev_rank) - self.find_rank() > 0:
            return "(🔺"+str(int(prev_rank) - self.find_rank())+")"
        elif int(prev_rank) - self.find_rank() < 0:
            return "(🔽"+str(-int(prev_rank) + self.find_rank())+")"
        else:
            return "(=)"

def get_video_id(video_url):
    parsed = urlparse(video_url)
    if parsed.hostname in ("www.youtube.com", "youtube.com"):
        return parse_qs(parsed.query).get("v", [None])[0]
    elif parsed.hostname == "youtu.be":
        return parsed.path.lstrip("/")
    return None

def get_youtube_view_count(video_url, api_key):
    video_id = get_video_id(video_url)
    if not video_id:
        return "N/A"

    api_url = "https://www.googleapis.com/youtube/v3/videos"
    params = {
        "part": "statistics",
        "id": video_id,
        "key": api_key
    }

    res = requests.get(api_url, params=params, timeout=10)
    res.raise_for_status()
    data = res.json()

    items = data.get("items", [])
    if not items:
        return "N/A"

    view_count = items[0]["statistics"].get("viewCount")
    return int(view_count) if view_count is not None else "N/A"

# Youtube view count
Youtube_rank = get_youtube_view_count(video_url, YOUTUBE_API_KEY)

# Chart
Melon_top = Scrape(URL='https://www.melon.com/chart/index.htm', header=h)
Melon_top.Melon_data()
Melon_top_rank = Melon_top.find_rank()
Melon_top_rank_change = Melon_top.rank_change(rank[0])

Melon_hot = Scrape(URL='https://www.melon.com/chart/hot100/index.htm', header=h)
Melon_hot.Melon_data()
Melon_hot_rank = Melon_hot.find_rank()
Melon_hot_rank_change = Melon_hot.rank_change(rank[1])

now = datetime.now().strftime('%Y%m%d')
Genie = Scrape(URL=f'https://www.genie.co.kr/chart/top200?ditc=D&ymd={now}&hh=15&rtm=Y', header=h)
Genie.Genie_data()
Genie_rank = Genie.find_rank()
Genie_rank_change = Genie.rank_change(rank[2])

Bugs = Scrape(URL='https://music.bugs.co.kr/chart', header=h)
Bugs.Bugs_data()
Bugs_rank = Bugs.find_rank()
Bugs_rank_change = Bugs.rank_change(rank[3])

Flo_ChartData = FloChartData()
for i in range(100):
    if target_title in Flo_ChartData[i].title: 
        Flo_rank = Flo_ChartData[i].rank
        break
    else: Flo_rank = '-'
if rank[4] == '-' or Flo_rank == '-': Flo_rank_change = ''
elif int(rank[4]) - Flo_rank > 0:
    Flo_rank_change = "(🔺"+str(int(rank[4]) - Flo_rank)+")"
elif int(rank[4]) - Flo_rank < 0:
    Flo_rank_change = "(🔽"+str(-int(rank[4]) + Flo_rank)+")"
else:
    Flo_rank_change = "(=)"


Vibe_ChartData = VibeChartData()
for i in range(100):
    if target_title in Vibe_ChartData[i].title: 
       Vibe_rank = Vibe_ChartData[i].rank
       break
    else: 
        Vibe_rank = '-'
if rank[5] == '-' or Vibe_rank == '-': Vibe_rank_change = ''
elif int(rank[5]) - Vibe_rank > 0:
    Vibe_rank_change = "(🔺"+str(int(rank[5]) - Vibe_rank)+")"
elif int(rank[5]) - Vibe_rank < 0:
    Vibe_rank_change = "(🔽"+str(-int(rank[5]) + Vibe_rank)+")"
else:
    Vibe_rank_change = "(=)"

#Date and Time
from datetime import datetime
current_datetime = datetime.now()
rounded_datetime = current_datetime.replace(minute=0, second=0, microsecond=0)
formatted_datetime = rounded_datetime.strftime("%Y-%m-%d %H:%M")

#Ranking
f = open(rankfile_path,'w', encoding='utf-8')
f.write("{0}\n{1}\n{2}\n{3}\n{4}\n{5}".format(Melon_top_rank,Melon_hot_rank,Genie_rank,Bugs_rank,Flo_rank,Vibe_rank))
f.close()

#Print Text
maintext = '❤ {0} {1} \n\n멜론TOP100 {2} {10}\n멜론HOT100 {3} {11}\n지니 {4} {12}\n벅스 {5} {13}\n플로 {6} {14}\n바이브 {7} {15}\n🎞️  {8}회\n\n{9}'\
    .format(target_title, formatted_datetime, Melon_top_rank, Melon_hot_rank, Genie_rank, Bugs_rank, Flo_rank, Vibe_rank, Youtube_rank, hashtag,\
            Melon_top_rank_change, Melon_hot_rank_change, Genie_rank_change, Bugs_rank_change, Flo_rank_change, Vibe_rank_change)
print(maintext)

#X Bot
import tweepy
client = tweepy.Client(bearer_token,key,keySecret,accessToken,accessTokenSecret)
#Posting
client.create_tweet(text=maintext)