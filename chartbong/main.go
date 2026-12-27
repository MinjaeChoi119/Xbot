package main

import (
	"embed"
	"io/fs"
	"log"

	"chartbong/core"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var files embed.FS

func main() {
	assets, err := fs.Sub(files, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	if err := wails.Run(&options.App{
		Title: "차트응원봉", Width: 1120, Height: 780, DisableResize: true, Frameless: true,
		BackgroundColour:   options.NewRGB(238, 241, 248),
		AssetServer:        &assetserver.Options{Assets: assets},
		Bind:               []any{&core.Service{}},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "chartbong-5b1f0c52"},
		Windows: &windows.Options{Messages: &windows.Messages{
			InstallationRequired: "화면을 보여 주는 부품(마이크로소프트 WebView2)이 필요해요. 확인을 누르면 설치해요. 잠시 기다려 주세요. ",
			UpdateRequired:       "화면을 보여 주는 부품(마이크로소프트 WebView2)을 업데이트해야 해요. 확인을 누르면 업데이트해요. ",
			MissingRequirements:  "준비할 것이 있어요",
			Webview2NotInstalled: "WebView2가 설치되지 않았어요",
			Error:                "문제가 생겼어요",
			FailedToInstall:      "설치하지 못했어요. 인터넷 연결을 확인하고 다시 열어 주세요.",
			DownloadPage:         "이 프로그램에는 WebView2가 필요해요. 확인을 누르면 받는 곳을 열어요.",
			PressOKToInstall:     "확인을 누르면 설치해요.",
			ContactAdmin:         "이 프로그램에는 WebView2가 필요해요. 컴퓨터 관리자에게 물어봐 주세요.",
			InvalidFixedWebview2: "WebView2를 열지 못했어요.",
			WebView2ProcessCrash: "화면이 멈췄어요. 프로그램을 다시 열어 주세요.",
		}},
	}); err != nil {
		log.Fatal(err)
	}
}
