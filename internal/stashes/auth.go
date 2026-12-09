package stashes

import (
  "bytes"
  "encoding/json"
  "fmt"
  "io"
  "net/http"
  "os"
  "strings"
)

type supabaseAuthResponse struct {
  AccessToken string `json:"access_token"`
  RefreshToken string `json:"refresh_token"`
  ExpiresIn int `json:"expires_in"`
  User struct { ID string `json:"id"`; Email string `json:"email"`; UserMetadata map[string]any `json:"user_metadata"` } `json:"user"`
  Error string `json:"error"`
  Msg string `json:"msg"`
}

func supabaseAuthConfig() (string,string,bool) {
  base := strings.TrimRight(firstNonEmpty(os.Getenv("SUPABASE_URL"), os.Getenv("NODULES_SUPABASE_URL")), "/")
  key := firstNonEmpty(os.Getenv("SUPABASE_ANON_KEY"), os.Getenv("NODULES_SUPABASE_ANON_KEY"))
  return base, key, base != "" && key != ""
}

func (s *Server) supabaseRequest(path string, body any, accessToken string) (supabaseAuthResponse, int, error) {
  base, key, ok := supabaseAuthConfig()
  if !ok { return supabaseAuthResponse{}, http.StatusServiceUnavailable, fmt.Errorf("Supabase authentication is not configured") }
  raw, err := json.Marshal(body); if err != nil { return supabaseAuthResponse{}, 500, err }
  req, err := http.NewRequest(http.MethodPost, base+"/auth/v1/"+path, bytes.NewReader(raw)); if err != nil { return supabaseAuthResponse{}, 500, err }
  req.Header.Set("apikey", key); req.Header.Set("Content-Type","application/json")
  if accessToken != "" { req.Header.Set("Authorization","Bearer "+accessToken) }
  resp, err := (&http.Client{}).Do(req); if err != nil { return supabaseAuthResponse{}, 502, err }
  defer resp.Body.Close()
  var out supabaseAuthResponse
  _ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
  if resp.StatusCode >= 400 { msg := firstNonEmpty(out.Error, out.Msg); if msg == "" { msg = "Supabase authentication failed" }; return out, resp.StatusCode, fmt.Errorf("%s", msg) }
  return out, resp.StatusCode, nil
}

func (s *Server) setAuthCookie(w http.ResponseWriter, token string) {
  http.SetCookie(w, &http.Cookie{Name:"stashes_access",Value:token,Path:"/",HttpOnly:true,Secure:true,SameSite:http.SameSiteLaxMode,MaxAge:86400})
}

func (s *Server) clearAuthCookie(w http.ResponseWriter) {
  http.SetCookie(w, &http.Cookie{Name:"stashes_access",Value:"",Path:"/",HttpOnly:true,Secure:true,SameSite:http.SameSiteLaxMode,MaxAge:-1})
}

func (s *Server) handleAuthSignUp(w http.ResponseWriter, r *http.Request) {
  if r.Method != http.MethodPost { writeJSON(w,405,map[string]string{"error":"method not allowed"}); return }
  var body struct{ Email string `json:"email"`; Password string `json:"password"`; Username string `json:"username"` }
  if err:=json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&body); err!=nil || !strings.Contains(body.Email,"@") || len(body.Password)<8 { writeJSON(w,400,map[string]string{"error":"valid email and a password of at least 8 characters are required"}); return }
  out,_,err:=s.supabaseRequest("signup",map[string]any{"email":strings.TrimSpace(body.Email),"password":body.Password,"data":map[string]any{"username":strings.TrimSpace(body.Username)}}, "")
  if err!=nil { writeJSON(w,400,map[string]string{"error":err.Error()}); return }
  if out.AccessToken!="" { s.setAuthCookie(w,out.AccessToken) }
  writeJSON(w,200,map[string]any{"authenticated":out.AccessToken!="","email":out.User.Email,"message":map[bool]string{true:"Account created",false:"Account created. Check your email to confirm it before signing in."}[out.AccessToken!=""]})
}

func (s *Server) handleAuthSignIn(w http.ResponseWriter, r *http.Request) {
  if r.Method != http.MethodPost { writeJSON(w,405,map[string]string{"error":"method not allowed"}); return }
  var body struct{ Email string `json:"email"`; Password string `json:"password"` }
  if err:=json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&body); err!=nil { writeJSON(w,400,map[string]string{"error":"invalid request"}); return }
  out,_,err:=s.supabaseRequest("token?grant_type=password",map[string]any{"email":strings.TrimSpace(body.Email),"password":body.Password}, "")
  if err!=nil { writeJSON(w,401,map[string]string{"error":err.Error()}); return }
  if out.AccessToken == "" { writeJSON(w,502,map[string]string{"error":"Authentication provider returned no session"}); return }
  s.setAuthCookie(w,out.AccessToken)
  writeJSON(w,200,map[string]any{"authenticated":true,"email":out.User.Email})
}

func (s *Server) handleAuthSignOut(w http.ResponseWriter, r *http.Request) {
  if r.Method != http.MethodPost { writeJSON(w,405,map[string]string{"error":"method not allowed"}); return }
  s.clearAuthCookie(w)
  if c,err:=r.Cookie("stashes_session"); err==nil { s.store.DeleteSession(c.Value) }
  writeJSON(w,200,map[string]any{"authenticated":false})
}

func (s *Server) supabaseCurrentUser(token string) (User,bool) {
  base,key,ok:=supabaseAuthConfig(); if !ok || token=="" { return User{},false }
  req,err:=http.NewRequest(http.MethodGet,base+"/auth/v1/user",nil); if err!=nil{return User{},false}
  req.Header.Set("apikey",key); req.Header.Set("Authorization","Bearer "+token)
  resp,err:=(&http.Client{}).Do(req); if err!=nil{return User{},false}; defer resp.Body.Close()
  if resp.StatusCode>=400{return User{},false}
  var u struct{ ID string `json:"id"`; Email string `json:"email"`; UserMetadata map[string]any `json:"user_metadata"` }
  if json.NewDecoder(resp.Body).Decode(&u)!=nil || u.ID=="" {return User{},false}
  username:=u.Email; if m,ok:=u.UserMetadata["username"].(string); ok && strings.TrimSpace(m)!="" { username=m }
  return User{AuthID:u.ID,Email:u.Email,Username:username,GitHubID:"supabase:"+u.ID},true
}
