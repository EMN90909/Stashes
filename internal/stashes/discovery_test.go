package stashes

import ("net/http";"net/http/httptest";"testing";"strings";"encoding/xml")
func TestDiscoveryEndpoints(t *testing.T){
 store,ts:=newTestServer(t);defer ts.Close()
 store.packages["noqeri/demo"]=&Package{Namespace:"noqeri",Name:"demo",LatestVersion:"1.0.0",Description:"Demo <script> test",License:"MIT"}
 srv:=NewServer(store,nil)
 for _,path:=range []string{"/sitemap.xml","/catalog","/package/noqeri/demo"}{
  w:=httptest.NewRecorder();srv.ServeHTTP(w,httptest.NewRequest(http.MethodGet,path,nil));if w.Code!=200{t.Fatalf("%s: %d",path,w.Code)}
  if path=="/sitemap.xml"{var set discoveryURLSet;if err:=xml.Unmarshal(w.Body.Bytes(),&set);err!=nil{t.Fatal(err)};if !strings.Contains(w.Body.String(),canonicalSite+"/package/noqeri/demo"){t.Fatal("package absent from sitemap")}}
  if path=="/package/noqeri/demo" && strings.Contains(w.Body.String(),"Demo <script> test"){t.Fatal("unescaped package text")}
 }
 w:=httptest.NewRecorder();srv.ServeHTTP(w,httptest.NewRequest(http.MethodGet,"/package/noqeri/missing",nil));if w.Code!=404{t.Fatal("missing package not 404")}
 for _,path:=range []string{"/robots.txt","/llms.txt","/about","/BingSiteAuth.xml"}{resp,err:=http.Get(ts.URL+path);if err!=nil{t.Fatal(err)};resp.Body.Close();if resp.StatusCode!=200{t.Fatalf("%s: %d",path,resp.StatusCode)}}
}
