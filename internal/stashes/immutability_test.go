package stashes

import (
 "bytes"
 "encoding/base64"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "path/filepath"
 "sync"
 "testing"
)

func immutableInput(t *testing.T, value, auth string) PublishInput {
 t.Helper()
 root:=t.TempDir()
 if err:=os.MkdirAll(filepath.Join(root,"src"),0755);err!=nil{t.Fatal(err)}
 if err:=os.WriteFile(filepath.Join(root,"project.nqon"),[]byte("name = \"noqeri/immutable-test\"\nversion = \"1.2.0\"\nentry = \"src/main.noqeri\"\n"),0644);err!=nil{t.Fatal(err)}
 if err:=os.WriteFile(filepath.Join(root,"src","main.noqeri"),[]byte("print(\""+value+"\")\n"),0644);err!=nil{t.Fatal(err)}
 pack,err:=PackDirectoryToStash(root,"noqeri/immutable-test","1.2.0","Apache-2.0","test release")
 if err!=nil{t.Fatal(err)}
 return PublishInput{Namespace:"noqeri",Name:"immutable-test",Version:"1.2.0",License:"Apache-2.0",Description:"test release",Actor:auth,OwnerAuthID:auth,Provider:"cli",Pack:pack}
}
func verifyImmutable(t *testing.T, s *Store) {
 t.Helper()
 first:=immutableInput(t,"first","owner-a")
 second:=immutableInput(t,"different","owner-a")
 if _,err:=s.Publish(first);err!=nil{t.Fatal(err)}
 if _,err:=s.Publish(second);!errors.Is(err,ErrImmutableRelease){t.Fatalf("expected immutable conflict, got %v",err)}
 data,_,err:=s.ReadBlob(first.Namespace,first.Name,first.Version)
 if err!=nil||!bytes.Equal(data,first.Pack.Archive){t.Fatal("stored original bytes changed")}
 second.Version="1.2.1";second.OwnerAuthID="owner-b"
 if _,err:=s.Publish(second);!errors.Is(err,ErrPackageOwner){t.Fatalf("expected ownership conflict, got %v",err)}
 if _,err:=s.UpdatePackageMetadata("owner-a","noqeri","immutable-test","new-name","","");!errors.Is(err,ErrImmutableRelease){t.Fatalf("rename accepted: %v",err)}
 if _,err:=s.UpdatePackageMetadata("owner-a","noqeri","immutable-test","","","9.0.0");!errors.Is(err,ErrImmutableRelease){t.Fatalf("version edit accepted: %v",err)}
 if _,err:=s.UpdatePackageMetadata("owner-a","noqeri","immutable-test","","new description","");err!=nil{t.Fatal(err)}
}
func TestImmutableLocalRelease(t *testing.T){
 s,err:=NewStore(t.TempDir());if err!=nil{t.Fatal(err)}
 verifyImmutable(t,s)
}
func TestConcurrentImmutableLocalRelease(t *testing.T){
 s,err:=NewStore(t.TempDir());if err!=nil{t.Fatal(err)}
 a:=immutableInput(t,"a","owner");b:=immutableInput(t,"b","owner")
 var wg sync.WaitGroup;results:=make(chan error,2)
 for _,x:=range []PublishInput{a,b}{wg.Add(1);go func(in PublishInput){defer wg.Done();_,err:=s.Publish(in);results<-err}(x)}
 wg.Wait();close(results)
 accepted,conflicts:=0,0
 for err:=range results{if err==nil{accepted++}else if errors.Is(err,ErrImmutableRelease){conflicts++}else{t.Fatal(err)}}
 if accepted!=1||conflicts!=1{t.Fatalf("accepted=%d conflicts=%d",accepted,conflicts)}
}
func TestScopedOfficialPublisher(t *testing.T){
 t.Setenv("STASHES_PUBLISH_TOKEN","integration-test-only")
 t.Setenv("STASHES_ENABLE_DEV_AUTH","")
 t.Setenv("RENDER","true")
 _,ts:=newTestServer(t);defer ts.Close()
 in:=immutableInput(t,"official","publisher:noqeri")
 post:=func(namespace,token string)int{
  payload,_:=json.Marshal(map[string]string{"namespace":namespace,"name":in.Name,"version":in.Version,"description":in.Description,"license":in.License,"archive_base64":base64.StdEncoding.EncodeToString(in.Pack.Archive)})
  req,_:=http.NewRequest(http.MethodPost,ts.URL+"/v1/publish",bytes.NewReader(payload));req.Header.Set("Content-Type","application/json");req.Header.Set("Authorization","Bearer "+token)
  res,err:=http.DefaultClient.Do(req);if err!=nil{t.Fatal(err)};defer res.Body.Close();return res.StatusCode
 }
 if got:=post("noqeri","invalid");got!=401{t.Fatalf("bad token status %d",got)}
 if got:=post("other","integration-test-only");got!=403{t.Fatalf("unscoped token status %d",got)}
 if got:=post("noqeri","integration-test-only");got!=201{t.Fatalf("official publication status %d",got)}
 if got:=post("noqeri","integration-test-only");got!=409{t.Fatalf("duplicate status %d",got)}
}
func TestNeonImmutableRelease(t *testing.T){
 if os.Getenv("STASHES_TEST_POSTGRES")!="1"{t.Skip("requires isolated PostgreSQL integration database")}
 s,err:=NewStore(t.TempDir());if err!=nil{t.Fatal(err)};if s.neonDB==nil{t.Fatal("PostgreSQL unavailable")};defer s.neonDB.Close()
 verifyImmutable(t,s)
}
