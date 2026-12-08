package stashes

import (
 "encoding/json"
 "io"
 "net/http"
 "strings"
)

func (s *Server) handleUserPackages(w http.ResponseWriter, r *http.Request) {
 u,ok:=s.currentUser(r); if !ok { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"sign in required"}); return }
 writeJSON(w,http.StatusOK,map[string]any{"packages":s.store.UserPackages(u.AuthID)})
}

func (s *Server) handleUpdatePackage(w http.ResponseWriter, r *http.Request) {
 u,ok:=s.currentUser(r); if !ok { writeJSON(w,401,map[string]string{"error":"sign in required"}); return }
 parts:=strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path,"/api/v1/me/packages/"),"/"),"/")
 if len(parts)!=2 || r.Method!=http.MethodPatch { writeJSON(w,404,map[string]string{"error":"invalid package path"}); return }
 var body struct{Name string `json:"name"`; Description string `json:"description"`; Version string `json:"version"`}
 if err:=json.NewDecoder(io.LimitReader(r.Body,8192)).Decode(&body); err!=nil {writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 p,err:=s.store.UpdatePackageMetadata(u.AuthID,parts[0],parts[1],body.Name,body.Description,body.Version)
 if err!=nil {writeJSON(w,400,map[string]string{"error":err.Error()});return}
 writeJSON(w,200,map[string]any{"package":p})
}
