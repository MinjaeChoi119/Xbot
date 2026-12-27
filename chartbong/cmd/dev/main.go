// 개발용: 창 대신 브라우저로 같은 화면과 같은 코드를 시험한다. 배포하지 않는다.
package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path"
	"reflect"

	"chartbong/core"
)

const shim = `window.go={core:{Service:new Proxy({},{get:(_,m)=>(...a)=>fetch('/api/'+m,{method:'POST',body:JSON.stringify(a)}).then(async r=>{const j=await r.json();if(j.error)throw j.error;return j.value})})}};
window.runtime={WindowMinimise:()=>{window._min=1},Quit:()=>{window._quit=1},BrowserOpenURL:u=>{window._url=u},ClipboardSetText:t=>{window._clip=t;return Promise.resolve(true)}};`

func main() {
	core.SignInURL = os.Getenv("SIGNIN_URL")
	s := reflect.ValueOf(&core.Service{})
	http.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		b, _ := os.ReadFile("frontend/dist/index.html")
		_, _ = w.Write(bytes.Replace(b, []byte("<head>"), []byte("<head><script>"+shim+"</script>"), 1))
	})
	http.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		m := s.MethodByName(path.Base(r.URL.Path))
		var raw []json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&raw)
		args := make([]reflect.Value, len(raw))
		for i := range raw {
			v := reflect.New(m.Type().In(i))
			if err := json.Unmarshal(raw[i], v.Interface()); err != nil {
				log.Fatal(err)
			}
			args[i] = v.Elem()
		}
		out := map[string]any{}
		for _, v := range m.Call(args) {
			if e, ok := v.Interface().(error); ok {
				out["error"] = e.Error()
			} else if v.Type().String() != "error" {
				out["value"] = v.Interface()
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	http.Handle("/", http.FileServer(http.Dir("frontend/dist")))
	log.Fatal(http.ListenAndServe("127.0.0.1:"+os.Args[1], nil))
}
