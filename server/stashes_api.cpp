// SPDX-License-Identifier: MIT OR Apache-2.0
// Small native HTTP/bootstrap adapter for the Noqeri Stashes policy module.
// The package rules live in src/*.noqeri; this file only provides TCP and
// Supabase transport until the Noqeri HTTP FFI is available in the compiler.
#include <arpa/inet.h>
#include <curl/curl.h>
#include <netinet/in.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <unistd.h>

#include <algorithm>
#include <array>
#include <cctype>
#include <cstdint>
#include <cstdlib>
#include <cstring>
#include <iostream>
#include <map>
#include <sstream>
#include <stdexcept>
#include <string>
#include <string_view>
#include <vector>

namespace {
constexpr std::size_t kMaxRequest = 12u * 1024u * 1024u;
constexpr std::size_t kMaxResponse = 16u * 1024u * 1024u;

std::string env(const char* name) {
    const char* value = std::getenv(name);
    return value && *value ? value : std::string{};
}

// Prefer the Stashes configuration while accepting existing deployment secrets.
std::string registryEnv(const char* suffix) {
    const std::string current = std::string("STASHES_") + suffix;
    const std::string legacy = std::string("NODULES_") + suffix;
    const std::string value = env(current.c_str());
    return value.empty() ? env(legacy.c_str()) : value;
}

std::string trim(std::string value) {
    while (!value.empty() && std::isspace(static_cast<unsigned char>(value.back()))) value.pop_back();
    std::size_t first = 0;
    while (first < value.size() && std::isspace(static_cast<unsigned char>(value[first]))) ++first;
    return value.substr(first);
}

std::string lower(std::string value) {
    for (char& c : value) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    return value;
}

std::string jsonEscape(std::string_view value) {
    std::string out = "\"";
    for (char c : value) {
        switch (c) {
        case '\\': out += "\\\\"; break;
        case '"': out += "\\\""; break;
        case '\n': out += "\\n"; break;
        case '\r': out += "\\r"; break;
        case '\t': out += "\\t"; break;
        default: out += c; break;
        }
    }
    out += '"';
    return out;
}

std::string jsonField(std::string_view body, std::string_view name) {
    const std::string marker = std::string("\"") + std::string(name) + "\"";
    const std::size_t key = body.find(marker);
    if (key == std::string_view::npos) throw std::runtime_error("missing JSON field: " + std::string(name));
    std::size_t i = body.find(':', key + marker.size());
    if (i == std::string_view::npos) throw std::runtime_error("invalid JSON field");
    while (++i < body.size() && std::isspace(static_cast<unsigned char>(body[i]))) {}
    if (i >= body.size() || body[i] != '"') throw std::runtime_error("JSON field must be a string");
    ++i;
    std::string result;
    while (i < body.size()) {
        char c = body[i++];
        if (c == '"') return result;
        if (c == '\\' && i < body.size()) {
            const char escaped = body[i++];
            if (escaped == 'n') result += '\n';
            else if (escaped == 'r') result += '\r';
            else if (escaped == 't') result += '\t';
            else result += escaped;
        } else result += c;
    }
    throw std::runtime_error("unterminated JSON string");
}

std::string urlEncode(std::string_view value) {
    static constexpr char hex[] = "0123456789ABCDEF";
    std::string out;
    for (unsigned char c : value) {
        if (std::isalnum(c) || c == '-' || c == '_' || c == '.' || c == '~') out += static_cast<char>(c);
        else { out += '%'; out += hex[c >> 4]; out += hex[c & 15]; }
    }
    return out;
}

std::string urlDecode(std::string_view value) {
    std::string out;
    for (std::size_t i = 0; i < value.size(); ++i) {
        if (value[i] == '%' && i + 2 < value.size()) {
            auto digit = [](char c) -> int {
                if (c >= '0' && c <= '9') return c - '0';
                if (c >= 'a' && c <= 'f') return c - 'a' + 10;
                if (c >= 'A' && c <= 'F') return c - 'A' + 10;
                return -1;
            };
            int hi = digit(value[i + 1]), lo = digit(value[i + 2]);
            if (hi >= 0 && lo >= 0) { out += static_cast<char>((hi << 4) | lo); i += 2; continue; }
        }
        out += value[i];
    }
    return out;
}

struct CurlResult { long status = 0; std::string body; };
size_t receive(char* data, size_t size, size_t count, void* target) {
    auto* output = static_cast<std::string*>(target);
    const std::size_t length = size * count;
    if (output->size() + length > kMaxResponse) return 0;
    output->append(data, length);
    return length;
}

CurlResult request(const std::string& method, const std::string& url,
                   const std::string& body, const std::vector<std::string>& headers) {
    CURL* curl = curl_easy_init();
    if (!curl) throw std::runtime_error("libcurl initialization failed");
    struct curl_slist* list = nullptr;
    for (const auto& header : headers) list = curl_slist_append(list, header.c_str());
    CurlResult result;
    curl_easy_setopt(curl, CURLOPT_URL, url.c_str());
    curl_easy_setopt(curl, CURLOPT_HTTP_VERSION, CURL_HTTP_VERSION_1_1);
    if (method == "POST") curl_easy_setopt(curl, CURLOPT_POST, 1L);
    else curl_easy_setopt(curl, CURLOPT_CUSTOMREQUEST, method.c_str());
    curl_easy_setopt(curl, CURLOPT_FOLLOWLOCATION, 0L);
    curl_easy_setopt(curl, CURLOPT_CONNECTTIMEOUT, 5L);
    curl_easy_setopt(curl, CURLOPT_TIMEOUT, 30L);
    if (registryEnv("DEBUG") == "1") curl_easy_setopt(curl, CURLOPT_VERBOSE, 1L);
    curl_easy_setopt(curl, CURLOPT_SSL_VERIFYPEER, 1L);
    curl_easy_setopt(curl, CURLOPT_SSL_VERIFYHOST, 2L);
    // libcurl resolves the platform proxy environment itself. An explicit
    // override is available for locked-down deployments without changing the
    // normal Render path.
    const std::string proxy = registryEnv("HTTP_PROXY");
    if (!proxy.empty()) curl_easy_setopt(curl, CURLOPT_PROXY, proxy.c_str());
    curl_easy_setopt(curl, CURLOPT_HTTPHEADER, list);
    curl_easy_setopt(curl, CURLOPT_WRITEFUNCTION, receive);
    curl_easy_setopt(curl, CURLOPT_WRITEDATA, &result.body);
    if (!body.empty()) {
        curl_easy_setopt(curl, CURLOPT_POSTFIELDS, body.data());
        curl_easy_setopt(curl, CURLOPT_POSTFIELDSIZE, static_cast<long>(body.size()));
    }
    const CURLcode code = curl_easy_perform(curl);
    curl_easy_getinfo(curl, CURLINFO_RESPONSE_CODE, &result.status);
    curl_slist_free_all(list);
    curl_easy_cleanup(curl);
    if (code != CURLE_OK) throw std::runtime_error(std::string("Supabase request failed: ") + curl_easy_strerror(code));
    return result;
}

class Supabase {
public:
    Supabase() : url_(registryEnv("SUPABASE_URL")), key_(registryEnv("SUPABASE_ANON_KEY")) {
        if (url_.empty() || key_.empty()) throw std::runtime_error("STASHES_SUPABASE_URL and STASHES_SUPABASE_ANON_KEY are required (legacy NODULES_* accepted)");
        while (!url_.empty() && url_.back() == '/') url_.pop_back();
    }

    std::string rpc(const std::string& name, const std::string& json) const {
        const auto result = request("POST", url_ + "/rest/v1/rpc/" + name, json,
            {"apikey: " + key_, "Authorization: Bearer " + key_, "Content-Type: application/json"});
        if (result.status < 200 || result.status >= 300) throw std::runtime_error("Supabase RPC HTTP " + std::to_string(result.status) + ": " + result.body.substr(0, 512));
        return result.body;
    }

    std::string get(const std::string& path) const {
        const auto result = request("GET", url_ + "/rest/v1/" + path, {},
            {"apikey: " + key_, "Authorization: Bearer " + key_, "Accept: application/json"});
        if (result.status < 200 || result.status >= 300) throw std::runtime_error("Supabase GET HTTP " + std::to_string(result.status));
        return result.body;
    }

private:
    std::string url_, key_;
};

std::string unquoteJsonString(const std::string& value) {
    if (value.size() < 2 || value.front() != '"' || value.back() != '"') return value;
    return jsonField(std::string("{\"value\":") + value + "}", "value");
}

std::vector<unsigned char> base64Decode(std::string_view input) {
    static constexpr unsigned char invalid = 255;
    static const auto table = [] {
        std::array<unsigned char, 256> t{};
        t.fill(invalid);
        for (unsigned char i = 0; i < 26; ++i) t['A' + i] = i;
        for (unsigned char i = 0; i < 26; ++i) t['a' + i] = 26 + i;
        for (unsigned char i = 0; i < 10; ++i) t['0' + i] = 52 + i;
        t['+'] = 62; t['/'] = 63;
        return t;
    }();
    std::vector<unsigned char> out;
    unsigned int accumulator = 0; int bits = 0;
    for (unsigned char c : input) {
        if (c == '=') break;
        if (table[c] == invalid) continue;
        accumulator = (accumulator << 6) | table[c]; bits += 6;
        if (bits >= 8) { bits -= 8; out.push_back(static_cast<unsigned char>((accumulator >> bits) & 255)); }
    }
    return out;
}

struct Request { std::string method, path, query, body; std::map<std::string, std::string> headers; };

Request readRequest(int fd) {
    std::string data;
    char buffer[4096];
    while (data.find("\r\n\r\n") == std::string::npos) {
        const ssize_t got = recv(fd, buffer, sizeof(buffer), 0);
        if (got <= 0 || data.size() + static_cast<std::size_t>(got) > kMaxRequest) throw std::runtime_error("invalid or oversized request");
        data.append(buffer, static_cast<std::size_t>(got));
    }
    const std::size_t split = data.find("\r\n\r\n");
    std::istringstream lines(data.substr(0, split));
    std::string first; std::getline(lines, first);
    if (!first.empty() && first.back() == '\r') first.pop_back();
    std::istringstream requestLine(first); Request request; std::string target, version;
    requestLine >> request.method >> target >> version;
    if (request.method.empty() || target.empty() || version.rfind("HTTP/", 0) != 0) throw std::runtime_error("invalid HTTP request line");
    const std::size_t question = target.find('?');
    request.path = target.substr(0, question); request.query = question == std::string::npos ? "" : target.substr(question + 1);
    std::string line;
    while (std::getline(lines, line)) {
        if (!line.empty() && line.back() == '\r') line.pop_back();
        const std::size_t colon = line.find(':'); if (colon == std::string::npos) continue;
        request.headers[lower(trim(line.substr(0, colon)))] = trim(line.substr(colon + 1));
    }
    std::size_t contentLength = 0;
    if (auto it = request.headers.find("content-length"); it != request.headers.end()) contentLength = std::stoull(it->second);
    if (contentLength > kMaxRequest) throw std::runtime_error("request body too large");
    request.body = data.substr(split + 4);
    while (request.body.size() < contentLength) {
        const ssize_t got = recv(fd, buffer, sizeof(buffer), 0);
        if (got <= 0 || request.body.size() + static_cast<std::size_t>(got) > kMaxRequest) throw std::runtime_error("truncated request body");
        request.body.append(buffer, static_cast<std::size_t>(got));
    }
    request.body.resize(contentLength);
    return request;
}

void respond(int fd, int status, std::string_view contentType, std::string_view body) {
    const char* reason = status == 200 ? "OK" : status == 201 ? "Created" : status == 400 ? "Bad Request" : status == 401 ? "Unauthorized" : status == 404 ? "Not Found" : status == 405 ? "Method Not Allowed" : "Internal Server Error";
    std::ostringstream header;
    header << "HTTP/1.1 " << status << ' ' << reason << "\r\nContent-Type: " << contentType
           << "\r\nContent-Length: " << body.size() << "\r\nConnection: close\r\n\r\n";
    const std::string prefix = header.str();
    auto sendAll = [fd](const char* data, std::size_t length) {
        while (length != 0) {
            const ssize_t sent = send(fd, data, length, MSG_NOSIGNAL);
            if (sent <= 0) break;
            data += sent; length -= static_cast<std::size_t>(sent);
        }
    };
    sendAll(prefix.data(), prefix.size());
    if (!body.empty()) sendAll(body.data(), body.size());
}

std::vector<std::string> splitPath(const std::string& path) {
    std::vector<std::string> parts; std::size_t start = 0;
    while (start < path.size()) {
        while (start < path.size() && path[start] == '/') ++start;
        if (start == path.size()) break;
        std::size_t end = path.find('/', start); if (end == std::string::npos) end = path.size();
        parts.push_back(urlDecode(path.substr(start, end - start))); start = end;
    }
    return parts;
}

int serveOne(int fd, const Supabase& db) {
    try {
        const Request request = readRequest(fd);
        if (request.path == "/health" && (request.method == "GET" || request.method == "HEAD")) {
            const std::string body = "{\"status\":\"ok\",\"protocol\":\"nodules-v1\",\"packageFormat\":\"ndl-1\"}";
            respond(fd, 200, "application/json; charset=utf-8", request.method == "HEAD" ? "" : body); return 0;
        }
        if (request.path == "/v1/status" && request.method == "GET") {
            respond(fd, 200, "application/json; charset=utf-8", "{\"status\":\"ready\",\"protocol\":\"nodules-v1\",\"packageFormat\":\"ndl-1\",\"storage\":\"supabase\"}"); return 0;
        }
        if ((request.path == "/v1/index" || request.path == "/v1/packages") && request.method == "GET") {
            respond(fd, 200, "application/json; charset=utf-8", db.rpc("nodules_index", "{}")); return 0;
        }
        if (request.path == "/v1/search" && request.method == "GET") {
            std::string term;
            const std::string marker = "q="; const auto at = request.query.find(marker);
            if (at != std::string::npos) term = urlDecode(request.query.substr(at + marker.size()));
            term = term.substr(0, 64);
            if (term.empty()) { respond(fd, 200, "application/json; charset=utf-8", "[]"); return 0; }
            const std::string escaped = urlEncode("*" + term + "*");
            const std::string path = "nodules_packages?select=namespace,name,description&or=(name.ilike." + escaped + ",description.ilike." + escaped + ")&limit=25";
            respond(fd, 200, "application/json; charset=utf-8", db.get(path)); return 0;
        }
        const auto parts = splitPath(request.path);
        if (parts.size() == 6 && parts[0] == "v1" && parts[1] == "packages" && parts[5] == "download" && request.method == "GET") {
            const std::string args = "{\"p_namespace\":" + jsonEscape(parts[2]) + ",\"p_name\":" + jsonEscape(parts[3]) + ",\"p_version\":" + jsonEscape(parts[4]) + "}";
            const std::string encoded = unquoteJsonString(db.rpc("nodules_download", args));
            const auto bytes = base64Decode(encoded);
            if (bytes.empty()) { respond(fd, 404, "application/json; charset=utf-8", "{\"error\":\"release_not_found\"}"); return 0; }
            respond(fd, 200, "application/octet-stream", std::string_view(reinterpret_cast<const char*>(bytes.data()), bytes.size())); return 0;
        }
        if (request.path == "/v1/publish" && request.method == "POST") {
            auto token = request.headers.find("authorization");
            if (token == request.headers.end() || token->second.rfind("Bearer ", 0) != 0 || token->second.size() <= 7) {
                respond(fd, 401, "application/json; charset=utf-8", "{\"error\":\"publish_auth_required\"}"); return 0;
            }
            const std::string suppliedToken = token->second.substr(7);
            const std::string configuredToken = registryEnv("PUBLISH_TOKEN");
            if (!configuredToken.empty() && suppliedToken != configuredToken) {
                respond(fd, 401, "application/json; charset=utf-8", "{\"error\":\"publish_token_rejected\"}"); return 0;
            }
            const std::string rpcBody = "{\"p_namespace\":" + jsonEscape(jsonField(request.body, "namespace")) +
                ",\"p_name\":" + jsonEscape(jsonField(request.body, "name")) +
                ",\"p_version\":" + jsonEscape(jsonField(request.body, "version")) +
                ",\"p_entry\":" + jsonEscape(jsonField(request.body, "entry")) +
                ",\"p_archive_sha256\":" + jsonEscape(jsonField(request.body, "archive_sha256")) +
                ",\"p_archive_base64\":" + jsonEscape(jsonField(request.body, "archive_base64")) +
                ",\"p_publish_token\":" + jsonEscape(suppliedToken) +
                ",\"p_actor\":\"noqeri-cli\"}";
            respond(fd, 201, "application/json; charset=utf-8", db.rpc("nodules_publish", rpcBody)); return 0;
        }
        respond(fd, request.method == "GET" ? 404 : 405, "application/json; charset=utf-8", "{\"error\":\"not_found\"}");
    } catch (const std::exception& error) {
        const std::string message = std::string("{\"error\":") + jsonEscape(error.what()) + "}";
        respond(fd, 500, "application/json; charset=utf-8", message);
    }
    return 0;
}
} // namespace

int main() {
    try {
        curl_global_init(CURL_GLOBAL_DEFAULT);
        Supabase database;
        const int port = std::max(1, std::atoi(env("PORT").empty() ? "10000" : env("PORT").c_str()));
        const int server = socket(AF_INET, SOCK_STREAM, 0);
        if (server < 0) throw std::runtime_error("cannot create HTTP socket");
        int reuse = 1; setsockopt(server, SOL_SOCKET, SO_REUSEADDR, &reuse, sizeof(reuse));
        sockaddr_in address{}; address.sin_family = AF_INET; address.sin_port = htons(static_cast<uint16_t>(port)); address.sin_addr.s_addr = htonl(INADDR_ANY);
        if (bind(server, reinterpret_cast<sockaddr*>(&address), sizeof(address)) < 0 || listen(server, 64) < 0) throw std::runtime_error("cannot bind Stashes HTTP socket");
        std::cerr << "Stashes API listening on port " << port << "\n";
        for (;;) {
            const int client = accept(server, nullptr, nullptr);
            if (client < 0) continue;
            timeval timeout{15, 0};
            setsockopt(client, SOL_SOCKET, SO_RCVTIMEO, &timeout, sizeof(timeout));
            setsockopt(client, SOL_SOCKET, SO_SNDTIMEO, &timeout, sizeof(timeout));
            serveOne(client, database); close(client);
        }
    } catch (const std::exception& error) { std::cerr << "stashes-api: " << error.what() << '\n'; return 1; }
}
