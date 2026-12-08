package stashes

import (
  "fmt"
  "strings"
  "time"
)

func (s *Store) UserPackages(authID string) []*Package {
  s.mu.RLock(); defer s.mu.RUnlock()
  out:=make([]*Package,0)
  for _,p:=range s.packages { if p.OwnerAuthID==authID { cp:=*p; out=append(out,&cp) } }
  return out
}

func (s *Store) UpdatePackageMetadata(authID, ns, name, newName, description, version string) (*Package,error) {
  s.mu.Lock(); defer s.mu.Unlock()
  key:=ns+"/"+name; p,ok:=s.packages[key]; if !ok || p.OwnerAuthID!=authID { return nil,fmt.Errorf("package not found or not owned by this account") }
  if strings.TrimSpace(newName)!="" && newName!=name {
    newName=strings.ToLower(strings.TrimSpace(newName)); if !validIdent.MatchString(newName){return nil,fmt.Errorf("invalid package name")}
    if _,exists:=s.packages[ns+"/"+newName]; exists{return nil,fmt.Errorf("package name already exists")}
    delete(s.packages,key); p.Name=newName; key=ns+"/"+newName
  }
  if strings.TrimSpace(description)!="" { p.Description=strings.TrimSpace(description) }
  if strings.TrimSpace(version)!="" && version!=p.LatestVersion {
    if len(p.Releases)!=1 { return nil,fmt.Errorf("version editing is only available before a package has multiple releases") }
    p.Releases[0].Version=strings.TrimSpace(version); p.LatestVersion=p.Releases[0].Version
  }
  p.UpdatedAt=nowUTC()
  s.packages[key]=p; _=s.saveLocked()
  if s.neonDB!=nil { if err:=s.updateNeonMetadata(authID,ns,name,p); err!=nil{return nil,err} }
  cp:=*p; return &cp,nil
}
func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }
