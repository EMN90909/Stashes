package stashes

import (
 "encoding/json"
 "encoding/xml"
 "html/template"
 "net/http"
 "strings"
)

const canonicalSite = "https://stashes.noethric.xyz"

func (s *Server) discoveryRoutes() {
 for path, ct := range map[string]string{"/robots.txt":"text/plain; charset=utf-8", "/llms.txt":"text/plain; charset=utf-8", "/about":"text/html; charset=utf-8"} {
  name := strings.TrimPrefix(path,"/")
  if path == "/about" { name = "about.html" }
  s.mux.HandleFunc("GET "+path, func(w http.ResponseWriter,r *http.Request){ s.serveWebFile(w,name,ct) })
 }
 s.mux.HandleFunc("GET /sitemap.xml",s.discoverySitemap)
 s.mux.HandleFunc("GET /catalog",s.discoveryCatalog)
 s.mux.HandleFunc("GET /package/{namespace}/{name}",s.discoveryPackage)
}

func discoveryPath(p *Package) string { return "/package/"+p.Namespace+"/"+p.Name }
func discoveryPublic(p *Package) bool { return p != nil && validIdent.MatchString(p.Namespace) && validIdent.MatchString(p.Name) && p.LatestVersion != "" }
type discoveryURL struct { Loc string `xml:"loc"` }
type discoveryURLSet struct { XMLName xml.Name `xml:"urlset"`; Xmlns string `xml:"xmlns,attr"`; URLs []discoveryURL `xml:"url"` }
func (s *Server) discoverySitemap(w http.ResponseWriter,r *http.Request) {
 out:=discoveryURLSet{Xmlns:"http://www.sitemaps.org/schemas/sitemap/0.9"}
 for _,path:=range []string{"/","/about","/publish","/catalog"} { out.URLs=append(out.URLs,discoveryURL{canonicalSite+path}) }
 for _,p:=range s.store.List("","","name") { if discoveryPublic(p) { out.URLs=append(out.URLs,discoveryURL{canonicalSite+discoveryPath(p)}) } }
 data,err:=xml.MarshalIndent(out,"","  "); if err!=nil { http.Error(w,"sitemap unavailable",500);return }
 w.Header().Set("Content-Type","application/xml; charset=utf-8")
 w.Header().Set("Cache-Control","public, max-age=300")
 _,_=w.Write([]byte(xml.Header)); _,_=w.Write(data)
}

type discoveryPage struct { Title, Description, Canonical string; Packages []*Package; Package *Package; Schema template.JS }
var discoveryTemplate=template.Must(template.New("discovery").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}}</title><meta name="description" content="{{.Description}}"><meta name="robots" content="index,follow,max-snippet:-1"><link rel="canonical" href="{{.Canonical}}"><meta property="og:title" content="{{.Title}}"><meta property="og:description" content="{{.Description}}"><meta property="og:url" content="{{.Canonical}}"><meta property="og:type" content="website"><meta property="og:site_name" content="Stashes"><link rel="stylesheet" href="/assets/stashes.css">{{if .Schema}}<script type="application/ld+json">{{.Schema}}</script>{{end}}</head><body><main class="registry-section"><nav><a href="/">Stashes</a> · <a href="/catalog">Catalog</a> · <a href="/about">About</a> · <a href="/publish">Publish</a></nav>{{with .Package}}<h1>{{.Namespace}}/{{.Name}}</h1><p>{{.Description}}</p><p>Latest version: {{.LatestVersion}} · License: {{.License}} · Category: {{.Category}}</p><h2>Install with Noqeri CLI</h2><pre>cli add {{.Namespace}}/{{.Name}}</pre><p><a href="/api/v1/packages/{{.Namespace}}/{{.Name}}/{{.LatestVersion}}/download">Download latest .stash</a>{{if .RepositoryURL}} · <a href="{{.RepositoryURL}}" rel="nofollow ugc">Source repository</a>{{end}}</p><h2>Release history</h2><ul>{{range .Releases}}{{if not .Yanked}}<li>Version {{.Version}} · {{.PublishedAt}} · SHA-256: <code>{{.ArchiveIntegrity}}</code></li>{{end}}{{end}}</ul>{{else}}<h1>Noqeri package catalog</h1><p>Explore public Stashes packages, descriptions, versions and licenses.</p><ul>{{range .Packages}}<li><a href="/package/{{.Namespace}}/{{.Name}}">{{.Namespace}}/{{.Name}}</a> — {{.Description}} ({{.LatestVersion}})</li>{{else}}<li>No packages are currently listed.</li>{{end}}</ul>{{end}}</main></body></html>`))
func (s *Server) discoveryCatalog(w http.ResponseWriter,r *http.Request) {
 p:=discoveryPage{Title:"Noqeri package catalog — Stashes",Description:"Browse public Noqeri libraries and their releases in the Stashes registry.",Canonical:canonicalSite+"/catalog"}
 for _,pkg:=range s.store.List("","","name") { if discoveryPublic(pkg) { p.Packages=append(p.Packages,pkg) } }
 w.Header().Set("Content-Type","text/html; charset=utf-8"); _=discoveryTemplate.Execute(w,p)
}
func (s *Server) discoveryPackage(w http.ResponseWriter,r *http.Request) {
 pkg,ok:=s.store.Get(r.PathValue("namespace"),r.PathValue("name")); if !ok || !discoveryPublic(pkg) { http.NotFound(w,r);return }
 url:=canonicalSite+discoveryPath(pkg)
 schema,_:=json.Marshal(map[string]any{"@context":"https://schema.org","@type":"SoftwareSourceCode","name":pkg.Namespace+"/"+pkg.Name,"description":pkg.Description,"url":url,"version":pkg.LatestVersion,"programmingLanguage":"Noqeri","codeRepository":pkg.RepositoryURL})
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 _=discoveryTemplate.Execute(w,discoveryPage{Title:pkg.Namespace+"/"+pkg.Name+" — Noqeri package | Stashes",Description:pkg.Description,Canonical:url,Package:pkg,Schema:template.JS(schema)})
}
